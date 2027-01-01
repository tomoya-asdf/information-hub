package hub

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type Change struct {
	Collection string `json:"collection"`
	Operation
}

func (s *Store) Transaction(ctx context.Context, actor string, batch []Change) ([]Record, error) {
	return s.changes(ctx, actor, batch, nil)
}

func (s *Store) changes(ctx context.Context, actor string, batch []Change, allowed []string) (out []Record, err error) {
	err = s.Mutate(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = applyChanges(ctx, tx, actor, batch, allowed)
		return e
	})
	return
}

type reference struct {
	Collection string
	ID         string
	Field      string
}

func references(ctx context.Context, tx pgx.Tx, collection, id string, removing bool) ([]reference, error) {
	rows, err := tx.Query(ctx, `SELECT rr.source_collection, rr.source_id, rr.field FROM record_relations rr
 JOIN collections c ON c.slug=rr.source_collection
 JOIN schema_versions v ON (v.collection,v.version)=(c.slug,c.current_version)
 CROSS JOIN LATERAL jsonb_array_elements(v.definition->'relations') rel
 WHERE rr.target_collection=$1 AND rr.target_id=$2 AND rel->>'field'=rr.field
 AND CASE WHEN $3::boolean THEN rel->>'onDelete' IN ('unlink','cascade') ELSE coalesce(rel->'onUpdate','{}'::jsonb) <> '{}'::jsonb END
 ORDER BY 1,2,3 LIMIT 501`, collection, id, removing)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[reference])
}

func applyChanges(ctx context.Context, tx pgx.Tx, actor string, batch []Change, allowed []string) ([]Record, error) {
	if len(batch) == 0 || len(batch) > 500 {
		return nil, Invalid("一括操作は1〜500件です")
	}
	collections := map[string]Collection{}
	schemas := map[string]*jsonschema.Schema{}
	load := func(slug string) (Collection, error) {
		if c, ok := collections[slug]; ok {
			return c, nil
		}
		if allowed != nil && !slices.Contains(allowed, slug) {
			return Collection{}, &Error{403, "Collection access denied"}
		}
		c, err := scanCollection(tx.QueryRow(ctx, selectCollection+" WHERE c.slug=$1", slug))
		if err != nil {
			return c, err
		}
		for _, rel := range c.Relations {
			if allowed != nil && !slices.Contains(allowed, rel.Collection) {
				return c, &Error{403, "Collection access denied for record relations"}
			}
		}
		schema, err := compile(c.Definition)
		if err != nil {
			return c, err
		}
		collections[slug] = c
		schemas[slug] = schema
		return c, nil
	}
	steps := 0
	visiting := map[string]bool{}
	var apply func(Change) (Record, error)
	apply = func(item Change) (Record, error) {
		steps++
		if steps > 500 || len(visiting) > 20 {
			return Record{}, Invalid("連鎖操作の上限を超えました")
		}
		c, err := load(item.Collection)
		if err != nil {
			return Record{}, err
		}
		key := c.Slug + "/" + item.ID
		if visiting[key] {
			return Record{}, Conflict("連鎖操作が循環しています")
		}
		visiting[key] = true
		defer delete(visiting, key)
		r, kind, err := writeRecord(ctx, tx, c, schemas[c.Slug], item.Operation)
		if err != nil {
			return r, err
		}
		if err = publish(ctx, tx, kind, c.Slug, r.ID); err != nil {
			return r, err
		}
		if err = audit(ctx, tx, actor, kind, c.Slug+"/"+r.ID); err != nil {
			return r, err
		}
		if kind == "record.created" {
			return r, nil
		}
		refs, err := references(ctx, tx, c.Slug, r.ID, kind == "record.deleted")
		if err != nil {
			return r, err
		}
		if len(refs) > 500 {
			return r, Conflict("参照が500件を超えています")
		}
		for _, ref := range refs {
			// MCP write tools authorize one record only. Never propagate into other records.
			if strings.HasPrefix(actor, "mcp:") && allowed != nil && !slices.Contains(allowed, ref.Collection) {
				return r, &Error{403, "Collection access denied"}
			}
			child, err := load(ref.Collection)
			if err != nil {
				return r, err
			}
			for _, rel := range child.Relations {
				if rel.Field != ref.Field {
					continue
				}
				removing := kind == "record.deleted"
				if removing && (rel.OnDelete == "" || rel.OnDelete == "restrict") || !removing && len(rel.OnUpdate) == 0 {
					continue
				}
				if strings.HasPrefix(actor, "mcp:") {
					return r, &Error{403, "Cascading writes are not allowed via MCP"}
				}
				src, err := scanRecord(tx.QueryRow(ctx, "SELECT "+recordColumns+" FROM records WHERE collection=$1 AND id=$2", ref.Collection, ref.ID))
				if err == pgx.ErrNoRows {
					continue
				}
				if err != nil {
					return r, err
				}
				next := Operation{Action: "update", RecordInput: RecordInput{ID: src.ID, Revision: src.Revision, Data: src.Data}}
				if removing {
					if rel.OnDelete == "cascade" {
						next.Action = "delete"
					} else if rel.Many {
						ids, _ := src.Data[rel.Field].([]any)
						src.Data[rel.Field] = slices.DeleteFunc(ids, func(v any) bool { return v == r.ID })
					} else {
						delete(src.Data, rel.Field)
					}
				} else {
					changed := false
					for dest, field := range rel.OnUpdate {
						value := fieldValue(r, field)
						if compare(src.Data[dest], value) != 0 {
							changed = true
							if value == nil {
								delete(src.Data, dest)
							} else {
								src.Data[dest] = value
							}
						}
					}
					if !changed {
						continue
					}
				}
				if _, err := apply(Change{ref.Collection, next}); err != nil {
					return r, err
				}
			}
		}
		return r, nil
	}
	out := []Record{}
	for i, item := range batch {
		record, err := apply(item)
		if err != nil {
			e := PublicError(err)
			return nil, &Error{e.Status, fmt.Sprintf("操作 %d: %s", i+1, e.Message)}
		}
		out = append(out, record)
	}
	return out, nil
}
