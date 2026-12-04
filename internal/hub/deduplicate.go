package hub

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Deduplication struct {
	Fields []string `json:"fields"`
	Keep   string   `json:"keep,omitempty"`
	Apply  bool     `json:"apply,omitempty"`
}

type Duplicate struct {
	KeepID   string `json:"keepId"`
	DeleteID string `json:"deleteId"`
}

type DeduplicationResult struct {
	Matches int         `json:"matches"`
	Deleted int         `json:"deleted"`
	Records []Duplicate `json:"records"`
}

func (s *Store) Deduplicate(ctx context.Context, actor, slug string, in Deduplication) (DeduplicationResult, error) {
	result := DeduplicationResult{Records: []Duplicate{}}
	if len(in.Fields) == 0 || len(in.Fields) > 10 || in.Keep != "" && in.Keep != "oldest" && in.Keep != "newest" {
		return result, Invalid("1〜10 個の重複判定フィールドと、残すレコードの条件を確認してください")
	}
	seen := map[string]bool{}
	for _, field := range in.Fields {
		if field == "" || len(field) > 200 || seen[field] {
			return result, Invalid("重複判定フィールドが無効です")
		}
		seen[field] = true
	}
	err := s.Mutate(ctx, func(tx pgx.Tx) error {
		if err := requireCollection(ctx, tx, slug); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `WITH keyed AS (
			SELECT id, created_at, (SELECT jsonb_agg(r.data->f ORDER BY f) FROM unnest($2::text[]) f) AS key_values
			FROM records r WHERE collection=$1 AND r.data ?& $2::text[]
			AND NOT EXISTS (SELECT FROM unnest($2::text[]) f WHERE r.data->f='null'::jsonb)
		), ranked AS (
			SELECT id, first_value(id) OVER duplicate_window AS keep_id, row_number() OVER duplicate_window AS rank
			FROM keyed WINDOW duplicate_window AS (PARTITION BY key_values ORDER BY
				CASE WHEN $3::boolean THEN created_at END DESC,
				CASE WHEN NOT $3::boolean THEN created_at END ASC, id ASC)
		) SELECT keep_id, id, count(*) OVER() FROM ranked WHERE rank>1 ORDER BY keep_id,id LIMIT 500`, slug, in.Fields, in.Keep == "newest")
		if err != nil {
			return err
		}
		result.Records, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Duplicate, error) {
			var match Duplicate
			err := row.Scan(&match.KeepID, &match.DeleteID, &result.Matches)
			return match, err
		})
		if err != nil {
			return err
		}
		if result.Records == nil {
			result.Records = []Duplicate{}
		}
		if !in.Apply || len(result.Records) == 0 {
			return nil
		}
		remove := make([]string, 0, len(result.Records))
		for _, match := range result.Records {
			remove = append(remove, match.DeleteID)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM records WHERE collection=$1 AND id=ANY($2)`, slug, remove); err != nil {
			return err
		}
		for _, key := range remove {
			if err := publish(ctx, tx, "record.deleted", slug, key); err != nil {
				return err
			}
			if err := audit(ctx, tx, actor, "record.deduplicate", slug+"/"+key); err != nil {
				return err
			}
		}
		result.Deleted = len(remove)
		return nil
	})
	return result, err
}
