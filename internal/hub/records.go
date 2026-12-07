package hub

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"information-hub/internal/db/sqlc"
)

const recordColumns = `collection,id,version,revision,data,created_at,updated_at`
const recordScanLimit = 50000

type recordReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func scanRecord(row pgx.Row) (Record, error) {
	var r Record
	var raw []byte
	if err := row.Scan(&r.Collection, &r.ID, &r.Version, &r.Revision, &raw, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return r, err
	}
	return r, jsonValue(raw, &r.Data)
}

func readRecords(ctx context.Context, db recordReader, slug string) ([]Record, error) {
	rows, err := db.Query(ctx, `SELECT `+recordColumns+` FROM records WHERE collection=$1 ORDER BY id LIMIT $2`, slug, recordScanLimit+1)
	if err != nil {
		return nil, err
	}
	records, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Record, error) { return scanRecord(r) })
	if len(records) > recordScanLimit {
		return nil, &Error{422, "この操作は 50,000 件以下のコレクションに対応しています"}
	}
	return records, err
}

func (s *Store) Record(ctx context.Context, slug, key string) (Record, error) {
	return scanRecord(s.Pool.QueryRow(ctx, `SELECT `+recordColumns+` FROM records WHERE collection=$1 AND id=$2`, slug, key))
}

func (s *Store) Batch(ctx context.Context, actor, slug string, ops []Operation) ([]Record, error) {
	return s.batch(ctx, actor, slug, nil, ops)
}

func (s *Store) BatchMCP(ctx context.Context, actor, slug string, collections []string, op Operation) ([]Record, error) {
	return s.batch(ctx, actor, slug, collections, []Operation{op})
}

func (s *Store) batch(ctx context.Context, actor, slug string, collections []string, ops []Operation) ([]Record, error) {
	if len(ops) == 0 || len(ops) > 500 {
		return nil, Invalid("一括操作は 1〜500 件を指定してください")
	}
	result := make([]Record, 0, len(ops))
	err := s.Mutate(ctx, func(tx pgx.Tx) error {
		c, err := scanCollection(tx.QueryRow(ctx, selectCollection+` WHERE c.slug=$1`, slug))
		if err != nil {
			return err
		}
		if collections != nil {
			for _, relation := range c.Relations {
				if !slices.Contains(collections, relation.Collection) {
					return &Error{403, "Collection access denied for record relations"}
				}
			}
		}
		schema, err := compile(c.Definition)
		if err != nil {
			return err
		}
		for i, op := range ops {
			record, kind, err := writeRecord(ctx, tx, c, schema, op)
			if err != nil {
				return &Error{PublicError(err).Status, fmt.Sprintf("操作 %d: %s", i+1, PublicError(err).Message)}
			}
			result = append(result, record)
			if err = publish(ctx, tx, kind, slug, record.ID); err != nil {
				return err
			}
			if err = audit(ctx, tx, actor, kind, slug+"/"+record.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}

func writeRecord(ctx context.Context, tx pgx.Tx, c Collection, schema *jsonschema.Schema, op Operation) (Record, string, error) {
	var record Record
	if op.ID != "" && !ValidSlug(op.ID) || op.Revision < 0 {
		return record, "", Invalid("レコード ID またはリビジョンが無効です")
	}
	if op.Action == "delete" {
		r, err := scanRecord(tx.QueryRow(ctx, `SELECT `+recordColumns+` FROM records WHERE collection=$1 AND id=$2`, c.Slug, op.ID))
		if err != nil {
			return r, "", err
		}
		if op.Revision != 0 && op.Revision != r.Revision {
			return r, "", Conflict("レコードは別の操作で更新されています")
		}
		_, err = tx.Exec(ctx, `DELETE FROM records WHERE collection=$1 AND id=$2`, c.Slug, op.ID)
		return r, "record.deleted", err
	}
	if op.Action != "create" && op.Action != "update" && op.Action != "upsert" {
		return record, "", Invalid("無効なレコード操作です")
	}
	if err := validateRecord(schema, op.Data); err != nil {
		return record, "", err
	}
	key := op.ID
	update := op.Action == "update"
	if op.Action == "upsert" {
		if key != "" && len(op.Match) > 0 {
			return record, "", Invalid("Upsert には ID か一意キーのいずれかを指定してください")
		}
		if key == "" {
			configured := false
			for _, fields := range c.Unique {
				if sameFields(fields, op.Match) {
					configured = true
					break
				}
			}
			if !configured {
				return record, "", Invalid("Upsert の match には設定済みの一意キーを指定してください")
			}
			values, complete := keyValues(op.Match, op.Data)
			if !complete {
				return record, "", Invalid("Upsert の一意キーに値が必要です")
			}
			var err error
			key, err = findMatch(ctx, tx, c.Slug, values, "")
			if err != nil {
				return record, "", err
			}
			update = key != ""
		} else if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM records WHERE collection=$1 AND id=$2)`, c.Slug, key).Scan(&update); err != nil {
			return record, "", err
		}
	}
	if update && key == "" {
		return record, "", Invalid("更新にはレコード ID が必要です")
	}
	if !update && op.Revision != 0 {
		return record, "", Conflict("更新対象のレコードが存在しません")
	}
	if key == "" {
		key = id()
	}
	for _, fields := range c.Unique {
		values, complete := keyValues(fields, op.Data)
		if !complete {
			continue
		}
		exclude := ""
		if update {
			exclude = key
		}
		match, err := findMatch(ctx, tx, c.Slug, values, exclude)
		if err != nil {
			return record, "", err
		}
		if match != "" {
			return record, "", Conflict("一意キーが重複しています: " + strings.Join(fields, ", "))
		}
	}
	kind := "record.created"
	var err error
	if update {
		kind = "record.updated"
		old, e := scanRecord(tx.QueryRow(ctx, `SELECT `+recordColumns+` FROM records WHERE collection=$1 AND id=$2`, c.Slug, key))
		if e != nil {
			return record, "", e
		}
		if op.Revision != 0 && op.Revision != old.Revision {
			return record, "", Conflict("レコードは別の操作で更新されています")
		}
		record, err = scanRecord(tx.QueryRow(ctx, `UPDATE records SET data=$3,version=$4,revision=revision+1,updated_at=now() WHERE collection=$1 AND id=$2 RETURNING `+recordColumns, c.Slug, key, op.Data, c.Version))
	} else {
		record, err = scanRecord(tx.QueryRow(ctx, `INSERT INTO records(collection,id,data,version) VALUES ($1,$2,$3,$4) RETURNING `+recordColumns, c.Slug, key, op.Data, c.Version))
	}
	if err == nil {
		err = syncRelations(ctx, tx, record, c.Relations)
	}
	return record, kind, err
}

func keyValues(fields []string, data Object) (Object, bool) {
	values := Object{}
	for _, field := range fields {
		if data[field] == nil {
			return nil, false
		}
		values[field] = data[field]
	}
	return values, true
}

func findMatch(ctx context.Context, tx pgx.Tx, slug string, values Object, exclude string) (string, error) {
	var match string
	err := tx.QueryRow(ctx, `SELECT coalesce((SELECT id FROM records r WHERE collection=$1 AND id<>$3
		AND NOT EXISTS (SELECT FROM jsonb_each($2::jsonb) m WHERE r.data->m.key IS DISTINCT FROM m.value) LIMIT 1),'')`, slug, values, exclude).Scan(&match)
	return match, err
}

func syncRelations(ctx context.Context, tx pgx.Tx, record Record, relations []Relation) error {
	if _, err := tx.Exec(ctx, `DELETE FROM record_relations WHERE source_collection=$1 AND source_id=$2`, record.Collection, record.ID); err != nil {
		return err
	}
	for _, rel := range relations {
		ids, err := relationIDs(rel, record.Data)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			continue
		}
		_, err = tx.Exec(ctx, `INSERT INTO record_relations(source_collection,source_id,field,target_collection,target_id)
			SELECT $1,$2,$3,$4,id FROM unnest($5::text[]) AS id`, record.Collection, record.ID, rel.Field, rel.Collection, ids)
		if err != nil {
			return err
		}
	}
	return nil
}

func publish(ctx context.Context, tx pgx.Tx, kind, slug, key string) error {
	event, err := sqlc.New(tx).AddEvent(ctx, sqlc.AddEventParams{Type: kind, Collection: slug, RecordID: key})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO webhook_deliveries(webhook_id,event_id) SELECT id,$1 FROM webhooks WHERE collection='' OR collection=$2`, event, slug)
	return err
}
