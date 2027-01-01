package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"information-hub/internal/db/sqlc"
)

const selectCollection = `SELECT c.slug,c.name,c.description,c.current_version,c.created_at,v.definition,
	(SELECT count(*) FROM records r WHERE r.collection=c.slug)
	FROM collections c JOIN schema_versions v ON (v.collection,v.version)=(c.slug,c.current_version)`

func scanCollection(row pgx.Row) (Collection, error) {
	var c Collection
	var raw []byte
	if err := row.Scan(&c.Slug, &c.Name, &c.Description, &c.Version, &c.CreatedAt, &raw, &c.Count); err != nil {
		return c, err
	}
	return c, jsonValue(raw, &c.Definition)
}

func (s *Store) Collections(ctx context.Context) ([]Collection, error) {
	rows, err := s.Pool.Query(ctx, selectCollection+` ORDER BY c.display_order,c.slug`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Collection, error) { return scanCollection(row) })
}

func (s *Store) Collection(ctx context.Context, slug string) (Collection, error) {
	return scanCollection(s.Pool.QueryRow(ctx, selectCollection+` WHERE c.slug=$1`, slug))
}

func (s *Store) Versions(ctx context.Context, slug string) ([]Version, error) {
	if _, err := s.Collection(ctx, slug); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT version,definition,created_at FROM schema_versions WHERE collection=$1 ORDER BY version DESC`, slug)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Version, error) {
		var v Version
		err := row.Scan(&v.Version, &v.Definition, &v.CreatedAt)
		return v, err
	})
}

func audit(ctx context.Context, tx pgx.Tx, actor, action, target string) error {
	return sqlc.New(tx).AddAudit(ctx, sqlc.AddAuditParams{Actor: actor, Action: action, Target: target})
}

func (s *Store) SaveCollection(ctx context.Context, actor, slug string, in CollectionInput) (Collection, error) {
	return s.saveCollectionChecked(ctx, actor, slug, in, nil)
}

func (s *Store) SaveMCPCollection(ctx context.Context, actor string, in CollectionInput, observed *Collection) (Collection, error) {
	var slug string
	if observed != nil {
		slug = in.Slug
	}
	return s.saveCollectionChecked(ctx, actor, slug, in, observed)
}

func (s *Store) saveCollectionChecked(ctx context.Context, actor, slug string, in CollectionInput, observed *Collection) (Collection, error) {
	var c Collection
	err := s.Mutate(ctx, func(tx pgx.Tx) error {
		if observed != nil {
			current, err := scanCollection(tx.QueryRow(ctx, selectCollection+` WHERE c.slug=$1`, slug))
			if err != nil {
				return err
			}
			before, _ := json.Marshal(observed.CollectionInput)
			actual, _ := json.Marshal(current.CollectionInput)
			if observed.Version != current.Version || !bytes.Equal(before, actual) {
				return Conflict("Collection changed. Reload its definition before retrying.")
			}
		}
		var err error
		c, err = saveCollection(ctx, tx, slug, in, nil)
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "collection.save", c.Slug)
	})
	return c, err
}

func saveCollection(ctx context.Context, tx pgx.Tx, slug string, in CollectionInput, planned map[string]bool) (Collection, error) {
	if slug != "" {
		in.Slug = slug
	}
	if !ValidSlug(in.Slug) || !validateName(in.Name) || len(in.Description) > 5000 {
		return Collection{}, Invalid("コレクション名、識別子または説明が無効です")
	}
	schema, err := compile(in.Definition)
	if err != nil {
		return Collection{}, err
	}
	for _, rel := range in.Relations {
		if rel.Collection == in.Slug || planned[rel.Collection] {
			continue
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM collections WHERE slug=$1)`, rel.Collection).Scan(&exists); err != nil {
			return Collection{}, err
		}
		if !exists {
			return Collection{}, Invalid("関連先コレクション %q が存在しません", rel.Collection)
		}
	}
	if slug == "" {
		_, err = tx.Exec(ctx, `INSERT INTO collections(slug,name,description,current_version) VALUES ($1,$2,$3,1)`, in.Slug, in.Name, in.Description)
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO schema_versions(collection,version,definition) VALUES ($1,1,$2)`, in.Slug, in.Definition)
		}
	} else {
		old, e := scanCollection(tx.QueryRow(ctx, selectCollection+` WHERE c.slug=$1`, slug))
		if e != nil {
			return Collection{}, e
		}
		version := old.Version
		var same bool
		if err = tx.QueryRow(ctx, `SELECT definition=$3::jsonb FROM schema_versions WHERE collection=$1 AND version=$2`, slug, version, in.Definition).Scan(&same); err != nil {
			return Collection{}, err
		}
		if !same {
			records, e := readRecords(ctx, tx, slug)
			if e != nil {
				return Collection{}, e
			}
			if _, e = tx.Exec(ctx, "DELETE FROM record_relations WHERE source_collection=$1", slug); e != nil {
				return Collection{}, e
			}
			for _, record := range records {
				if e = validateRecord(schema, record.Data); e != nil {
					return Collection{}, Conflict("現行データが新しいスキーマに適合しません。レコード: " + record.ID + ". " + e.Error())
				}
				if e = syncRelations(ctx, tx, record, in.Relations); e != nil {
					return Collection{}, e
				}
			}
			for _, fields := range in.Unique {
				var duplicate bool
				if e = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM records r WHERE r.collection=$1 AND r.data ?& $2::text[]
					AND NOT EXISTS (SELECT FROM unnest($2::text[]) f WHERE r.data->f='null'::jsonb)
					GROUP BY (SELECT jsonb_agg(r.data->f ORDER BY f) FROM unnest($2::text[]) f) HAVING count(*)>1)`, slug, fields).Scan(&duplicate); e != nil {
					return Collection{}, e
				}
				if duplicate {
					return Collection{}, Conflict("既存レコードに重複があります: " + strings.Join(fields, ", "))
				}
			}
			version++
			if _, err = tx.Exec(ctx, `INSERT INTO schema_versions(collection,version,definition) VALUES ($1,$2,$3)`, slug, version, in.Definition); err != nil {
				return Collection{}, err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE collections SET name=$2,description=$3,current_version=$4 WHERE slug=$1`, slug, in.Name, in.Description, version)
	}
	if err != nil {
		return Collection{}, err
	}
	return scanCollection(tx.QueryRow(ctx, selectCollection+` WHERE c.slug=$1`, in.Slug))
}

func (s *Store) DeleteCollection(ctx context.Context, actor, slug string) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		var referenced bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM collections c JOIN schema_versions v ON (v.collection,v.version)=(c.slug,c.current_version)
			WHERE c.slug<>$1 AND coalesce(v.definition->'relations','[]'::jsonb) @> jsonb_build_array(jsonb_build_object('collection',$1::text)))
			OR EXISTS(SELECT FROM resources WHERE (kind='queries' AND (definition->'query'->>'collection'=$1 OR definition->'query'->'mutation'->>'target'=$1 OR definition->'query'->'joins' @> jsonb_build_array(jsonb_build_object('collection',$1::text))))
			OR (kind='pages' AND definition->'designer'->>'collection'=$1)
			OR (kind='pages' AND EXISTS(SELECT FROM jsonb_array_elements(definition->'widgets') w WHERE w->>'collection'=$1 OR w->'query'->>'collection'=$1 OR w->'options'->>'bmiCollection'=$1 OR w->'options'->>'lookup'=$1 OR w->'query'->'joins' @> jsonb_build_array(jsonb_build_object('collection',$1::text)))))
			OR EXISTS(SELECT FROM webhooks WHERE collection=$1)`, slug).Scan(&referenced); err != nil {
			return err
		}
		if referenced {
			return Conflict("関連スキーマ、クエリ、ページまたは Webhook がこのコレクションを使用しています")
		}
		result, err := tx.Exec(ctx, `DELETE FROM collections WHERE slug=$1`, slug)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return Missing("コレクションが見つかりません")
		}
		return audit(ctx, tx, actor, "collection.delete", slug)
	})
}

func sameFields(a, b []string) bool {
	return len(a) == len(b) && slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func jsonValue(data []byte, out any) error {
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	return d.Decode(out)
}
