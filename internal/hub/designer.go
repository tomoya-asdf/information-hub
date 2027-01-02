package hub

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Join struct {
	Collection string   `json:"collection"`
	Local      string   `json:"local"`
	Foreign    string   `json:"foreign"`
	As         string   `json:"as"`
	Kind       string   `json:"kind,omitempty"`
	Filters    []Filter `json:"filters,omitempty"`
	GroupBy    []string `json:"groupBy,omitempty"`
	Metrics    []Metric `json:"metrics,omitempty"`
}
type Mutation struct {
	Action string    `json:"action"`
	Target string    `json:"target,omitempty"`
	Values []Formula `json:"values,omitempty"`
}

func reasonableExponent(s string) bool {
	i := strings.IndexAny(s, "eE")
	n, err := strconv.Atoi(s[i+1:])
	return err == nil && n >= -1000 && n <= 1000
}

func (q Query) Sources() []string {
	out := []string{q.Collection}
	for _, j := range q.Joins {
		out = append(out, j.Collection)
	}
	if q.Mutation != nil && q.Mutation.Target != "" {
		out = append(out, q.Mutation.Target)
	}
	return out
}

func (q Query) validateExtensions() error {
	if len(q.Joins) > 5 || len(q.Columns) > 32 || len(q.Params) > 64 {
		return Invalid("結合、計算列またはパラメーターの上限を超えています")
	}
	seen := map[string]bool{}
	for _, j := range q.Joins {
		if !ValidSlug(j.As) || seen[j.As] || j.Local == "" || j.Foreign == "" || !slices.Contains([]string{"", "left", "inner"}, j.Kind) {
			return Invalid("結合条件を確認してください")
		}
		seen[j.As] = true
		if err := (Query{Collection: j.Collection, Filters: j.Filters, GroupBy: j.GroupBy, Metrics: j.Metrics}).Validate(); err != nil {
			return err
		}
	}
	if _, err := plan(q.Columns); err != nil {
		return err
	}
	if q.Where != "" {
		if _, err := parseFormula(q.Where); err != nil {
			return err
		}
	}
	if q.Pivot != "" && (len(q.Metrics) != 1 || len(q.GroupBy) != 1 || q.GroupBy[0] == q.Pivot) {
		return Invalid("クロス集計には行、列、集計を各1つ指定してください")
	}
	if m := q.Mutation; m != nil {
		if !slices.Contains([]string{"create", "update", "delete"}, m.Action) || len(q.Metrics) > 0 || len(q.Joins) > 0 || m.Target != "" && (!ValidSlug(m.Target) || m.Action != "create") || len(m.Values) > 32 {
			return Invalid("操作クエリの設定を確認してください")
		}
		if m.Action != "delete" && len(m.Values) == 0 {
			return Invalid("書き込み項目が必要です")
		}
		for _, f := range m.Values {
			if f.As == "" {
				return Invalid("書き込み項目名を入力してください")
			}
			if _, err := parseFormula(f.Expr); err != nil {
				return err
			}
		}
	}
	return nil
}

// Push exact predicates, calendar intervals, and simple paging down to PostgreSQL.
// User supplied identifiers are always parameters, never SQL fragments.
func sourceRows(ctx context.Context, tx pgx.Tx, q Query) ([]Record, int, error) {
	args := []any{q.Collection}
	where := " FROM records WHERE collection=$1"
	bind := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	simple := q.Text == "" && len(q.Sort) == 0 && len(q.Metrics) == 0 && q.Where == "" && len(q.Joins) == 0 && len(q.Columns) == 0
	for _, f := range q.Filters {
		if strings.HasPrefix(f.Field, "$") {
			simple = false
			continue
		}
		if f.Op == "eq" && f.Value != nil {
			raw, err := json.Marshal(f.Value)
			if err != nil {
				return nil, 0, err
			}
			where += " AND data->(" + bind(f.Field) + "::text)=" + bind(raw) + "::jsonb"
		} else if f.Op == "dateRange" {
			simple = false
			b, ok := relativeDateBounds(f.Value, time.Now())
			if !ok {
				return nil, 0, Invalid("日付範囲が無効です")
			}
			expr := "(data->>" + bind(f.Field) + "::text)"
			where += " AND CASE WHEN pg_input_is_valid(" + expr + ", 'timestamptz') THEN " + expr + "::timestamptz >= " + bind(b.start) + " AND " + expr + "::timestamptz <= " + bind(b.end) + " ELSE false END"
		} else {
			simple = false
		}
	}
	count := -1
	limit, offset := recordScanLimit+1, 0
	if simple {
		if err := tx.QueryRow(ctx, "SELECT count(*)"+where, args...).Scan(&count); err != nil {
			return nil, 0, err
		}
		limit = q.Limit
		if limit == 0 {
			limit = 100
		}
		offset = q.Offset
	}
	rows, err := tx.Query(ctx, "SELECT "+recordColumns+where+" ORDER BY id LIMIT "+bind(limit)+" OFFSET "+bind(offset), args...)
	if err != nil {
		return nil, 0, err
	}
	records, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Record, error) { return scanRecord(r) })
	if len(records) > recordScanLimit {
		return nil, 0, &Error{422, "集計対象が50,000件を超えました。条件を追加してください"}
	}
	return records, count, err
}

func joinRows(ctx context.Context, tx pgx.Tx, left []Record, j Join) ([]Record, error) {
	sub := Query{Collection: j.Collection, Filters: j.Filters, Metrics: j.Metrics, GroupBy: j.GroupBy, Limit: recordScanLimit}
	right, count, err := sourceRows(ctx, tx, sub)
	if err != nil {
		return nil, err
	}
	if count > recordScanLimit {
		return nil, Invalid("結合先が50,000件を超えました。条件を追加してください")
	}
	result := runQuery(sub, right)
	index := map[string][]Object{}
	add := func(v any, row Object) {
		if v != nil {
			key := canonical(v)
			index[key] = append(index[key], row)
		}
	}
	for _, r := range result.Records {
		r.Data["$id"] = r.ID
		add(fieldValue(r, j.Foreign), r.Data)
	}
	for _, g := range result.Groups {
		add(g[j.Foreign], g)
	}
	out := []Record{}
	for _, r := range left {
		if _, used := r.Data[j.As]; used {
			return nil, Invalid("結合名が既存の列と重複しています")
		}
		v := fieldValue(r, j.Local)
		keys, ok := v.([]any)
		if !ok {
			keys = []any{v}
		}
		matched := false
		for _, key := range keys {
			for _, data := range index[canonical(key)] {
				if len(out) >= recordScanLimit {
					return nil, Invalid("結合結果が50,000件を超えました")
				}
				copy := r
				copy.Data = maps.Clone(r.Data)
				copy.Data[j.As] = data
				out = append(out, copy)
				matched = true
			}
		}
		if !matched && j.Kind != "inner" {
			if len(out) >= recordScanLimit {
				return nil, Invalid("結合結果が50,000件を超えました")
			}
			out = append(out, r)
		}
	}
	return out, nil
}

func queryTx(ctx context.Context, tx pgx.Tx, q Query) (QueryResult, error) {
	var empty QueryResult
	if err := checkQuery(ctx, tx, q); err != nil {
		return empty, err
	}
	rows, total, err := sourceRows(ctx, tx, q)
	if err != nil {
		return empty, err
	}
	if total >= 0 {
		return QueryResult{Records: rows, Groups: []Object{}, Total: total}, nil
	}
	return evaluateRows(ctx, tx, q, rows)
}
func evaluateRows(ctx context.Context, tx pgx.Tx, q Query, rows []Record) (QueryResult, error) {
	var empty QueryResult
	var err error
	// Base filters run before joins; where can reference joined fields and formula columns.
	if len(q.Joins) > 0 || q.Where != "" || len(q.Columns) > 0 {
		rows = runQuery(Query{Text: q.Text, Filters: q.Filters, Limit: recordScanLimit}, rows).Records
		q.Text = ""
		q.Filters = nil
		for _, j := range q.Joins {
			rows, err = joinRows(ctx, tx, rows, j)
			if err != nil {
				return empty, err
			}
		}
		fields, err := plan(q.Columns)
		if err != nil {
			return empty, err
		}
		m := newMachine(ctx, Object{"params": q.Params})
		filtered := rows[:0]
		for _, r := range rows {
			m.env["id"] = r.ID
			if err := fields.apply(m, r.Data); err != nil {
				return empty, err
			}
			if q.Where != "" {
				v, e := m.eval(q.Where)
				if e != nil {
					return empty, e
				}
				if _, ok := v.(bool); !ok {
					return empty, Invalid("条件式は真偽値を返してください")
				}
				if v != true {
					continue
				}
			}
			filtered = append(filtered, r)
		}
		rows = filtered
	}
	if q.Pivot == "" {
		return runQuery(q, rows), nil
	}
	return pivot(q, rows)
}

func pivot(q Query, rows []Record) (QueryResult, error) {
	row := q.GroupBy[0]
	metric := q.Metrics[0].As
	offset, limit := q.Offset, q.Limit
	if limit == 0 {
		limit = 100
	}
	q.GroupBy = append(q.GroupBy, q.Pivot)
	q.Offset = 0
	q.Limit = recordScanLimit
	result := runQuery(q, rows)
	items := map[string]Object{}
	groups := []Object{}
	keys := map[string]bool{}
	for _, g := range result.Groups {
		key := canonical(g[row])
		label := "col:" + canonical(g[q.Pivot])
		keys[label] = true
		if len(keys) > 128 || len(label) > 256 || label == row {
			return QueryResult{}, Invalid("クロス集計の列が無効です（最大128列）")
		}
		if items[key] == nil {
			items[key] = Object{row: g[row]}
			groups = append(groups, items[key])
		}
		items[key][label] = g[metric]
	}
	start := min(offset, len(groups))
	result.Groups = groups[start:min(start+limit, len(groups))]
	return result, nil
}

type QueryPreview struct {
	Query     Query          `json:"query"`
	Revisions map[string]int `json:"revisions"`
}

type ApplyOptions struct {
	Action   string        `json:"action"`
	Params   Object        `json:"params,omitempty"`
	Preview  *QueryPreview `json:"preview,omitempty"`
	MaxItems int           `json:"-"`
}

// /query and /run are always read-only previews. Writes require a separate endpoint.
func (s *Store) ApplyQuery(ctx context.Context, actor, slug string, opts ApplyOptions, allowed []string) ([]Record, error) {
	var out []Record
	err := s.Mutate(ctx, func(tx pgx.Tx) error {
		saved, err := loadResource[SavedQuery](ctx, tx, "queries", slug)
		if err != nil {
			return err
		}
		q := saved.Query
		op := q.Mutation
		if op == nil || op.Action != opts.Action {
			return Invalid("操作クエリの種類を確認してください")
		}
		for _, src := range q.Sources() {
			if allowed != nil && !slices.Contains(allowed, src) {
				return &Error{403, "Collection access denied"}
			}
		}
		if opts.MaxItems > 0 && (q.Limit > opts.MaxItems || q.Limit == 0 && opts.MaxItems < 100) {
			return Invalid("操作件数の設定がMCPの上限を超えます")
		}
		if opts.Preview != nil {
			before, _ := json.Marshal(opts.Preview.Query)
			actual, _ := json.Marshal(q)
			if string(before) != string(actual) {
				return Conflict("クエリが変更されました。もう一度確認してください")
			}
		}
		if opts.Params != nil {
			q.Params = opts.Params
		}
		result, err := queryTx(ctx, tx, q)
		if err != nil {
			return err
		}
		if opts.Preview != nil {
			current := map[string]int{}
			for _, r := range result.Records {
				current[r.ID] = r.Revision
			}
			if !maps.Equal(current, opts.Preview.Revisions) {
				return Conflict("操作対象が変更されました。もう一度確認してください")
			}
		}
		target := q.Collection
		if op.Target != "" {
			target = op.Target
		}
		m := newMachine(ctx, Object{"params": q.Params})
		batch := []Change{}
		for _, r := range result.Records {
			m.env["row"] = r.Data
			m.env["id"] = r.ID
			input := RecordInput{Data: Object{}}
			if op.Action != "create" {
				original, err := scanRecord(tx.QueryRow(ctx, "SELECT "+recordColumns+" FROM records WHERE collection=$1 AND id=$2", target, r.ID))
				if err != nil {
					return err
				}
				input = RecordInput{ID: r.ID, Revision: r.Revision, Data: original.Data}
			}
			for _, f := range op.Values {
				value, e := m.eval(f.Expr)
				if e != nil {
					return e
				}
				input.Data[f.As] = value
			}
			batch = append(batch, Change{target, Operation{Action: op.Action, RecordInput: input}})
		}
		if len(batch) == 0 {
			out = []Record{}
			return nil
		}
		out, err = applyChanges(ctx, tx, actor, batch, allowed)
		return err
	})
	return out, err
}
