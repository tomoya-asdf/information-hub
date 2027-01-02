package hub

import (
	"context"
	"encoding/json"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Filter struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}
type Sort struct {
	Field string `json:"field"`
	Desc  bool   `json:"desc,omitempty"`
}
type Metric struct {
	Op    string `json:"op"`
	Field string `json:"field,omitempty"`
	As    string `json:"as"`
}
type Query struct {
	Joins      []Join    `json:"joins,omitempty"`
	Columns    []Formula `json:"columns,omitempty"`
	Where      string    `json:"where,omitempty"`
	Params     Object    `json:"params,omitempty"`
	Pivot      string    `json:"pivot,omitempty"`
	Mutation   *Mutation `json:"mutation,omitempty"`
	Collection string    `json:"collection,omitempty"`
	Text       string    `json:"text,omitempty"`
	Filters    []Filter  `json:"filters,omitempty"`
	Sort       []Sort    `json:"sort,omitempty"`
	GroupBy    []string  `json:"groupBy,omitempty"`
	Metrics    []Metric  `json:"metrics,omitempty"`
	Limit      int       `json:"limit,omitempty"`
	Offset     int       `json:"offset,omitempty"`
}
type QueryResult struct {
	Records []Record `json:"records"`
	Groups  []Object `json:"groups"`
	Total   int      `json:"total"`
}

func (q Query) Validate() error {
	if err := q.validateExtensions(); err != nil {
		return err
	}
	external := strings.HasPrefix(q.Collection, "@")
	if external && (q.Mutation != nil || len(q.Joins) > 0) {
		return Invalid("外部データは読み取り専用で結合には使用できません")
	}
	if !ValidSlug(strings.TrimPrefix(q.Collection, "@")) || q.Limit < 0 || q.Limit > 500 || q.Offset < 0 || len(q.Text) > 500 || len(q.Filters) > 30 || len(q.Sort) > 10 || len(q.GroupBy) > 5 || len(q.Metrics) > 10 {
		return Invalid("クエリのコレクション、ページ範囲、または条件数が無効です")
	}
	for _, filter := range q.Filters {
		if filter.Field == "" || !slices.Contains([]string{"eq", "ne", "gt", "gte", "lt", "lte", "contains", "exists", "in", "dateRange"}, filter.Op) {
			return Invalid("無効なフィルター演算子またはフィールドです")
		}
		if filter.Op == "dateRange" {
			if _, ok := relativeDateBounds(filter.Value, time.Now()); !ok {
				return Invalid("dateRange の preset または timezone が無効です")
			}
		}
		if filter.Op == "in" {
			if _, ok := filter.Value.([]any); !ok {
				return Invalid("in の value は配列で指定してください")
			}
		}
	}
	for _, field := range q.Sort {
		if field.Field == "" {
			return Invalid("ソートフィールドが必要です")
		}
	}
	if len(q.GroupBy) > 0 && len(q.Metrics) == 0 {
		return Invalid("グループ化には集計指標が必要です")
	}
	seen := map[string]bool{}
	for _, field := range q.GroupBy {
		if field == "" || seen[field] {
			return Invalid("グループ化フィールドが無効です")
		}
		seen[field] = true
	}
	for _, m := range q.Metrics {
		if m.As == "" || seen[m.As] || !slices.Contains([]string{"count", "sum", "avg", "min", "max"}, m.Op) || m.Op != "count" && m.Field == "" {
			return Invalid("集計指標または出力キーが無効です")
		}
		seen[m.As] = true
	}
	return nil
}

func (s *Store) Query(ctx context.Context, q Query) (QueryResult, error) {
	if strings.HasPrefix(q.Collection, "@") {
		return s.externalQuery(ctx, q)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return QueryResult{}, err
	}
	defer tx.Rollback(ctx)
	result, err := queryTx(ctx, tx, q)
	if err != nil {
		return QueryResult{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return QueryResult{}, err
	}
	return result, nil
}

func (s *Store) Search(ctx context.Context, text string, limit, offset int) (QueryResult, error) {
	return s.SearchCollections(ctx, text, limit, offset, nil)
}

// SearchCollections applies both pagination and totals to the authorized collection set.
func (s *Store) SearchCollections(ctx context.Context, text string, limit, offset int, collections []string) (QueryResult, error) {
	if limit < 1 || limit > 500 || offset < 0 || strings.TrimSpace(text) == "" || len(text) > 500 {
		return QueryResult{}, Invalid("検索語とページ範囲を確認してください")
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return QueryResult{}, err
	}
	defer tx.Rollback(ctx)
	result := QueryResult{Groups: []Object{}}
	const where = ` FROM records WHERE ($2::text[] IS NULL OR collection=ANY($2))
		AND (strpos(lower(data::text),lower($1))>0 OR strpos(lower(id),lower($1))>0)`
	if err = tx.QueryRow(ctx, `SELECT count(*)`+where, text, collections).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := tx.Query(ctx, `SELECT `+recordColumns+where+` ORDER BY updated_at DESC,collection,id LIMIT $3 OFFSET $4`, text, collections, limit, offset)
	if err != nil {
		return result, err
	}
	result.Records, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Record, error) { return scanRecord(row) })
	if result.Records == nil {
		result.Records = []Record{}
	}
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

func runQuery(q Query, all []Record) QueryResult {
	now := time.Now()
	dateRanges := make(map[int]dateBounds)
	for i, f := range q.Filters {
		if f.Op == "dateRange" {
			if b, ok := relativeDateBounds(f.Value, now); ok {
				dateRanges[i] = b
			}
		}
	}
	var filtered = make([]Record, 0)
	for _, r := range all {
		if q.Text != "" {
			raw, _ := json.Marshal(r.Data)
			if !strings.Contains(strings.ToLower(string(raw)), strings.ToLower(q.Text)) && !strings.Contains(r.ID, strings.ToLower(q.Text)) {
				continue
			}
		}
		matches := true
		for i, f := range q.Filters {
			value := fieldValue(r, f.Field)
			if f.Op == "dateRange" {
				b, ok := dateRanges[i]
				if !ok || !b.matches(value) {
					matches = false
					break
				}
				continue
			}
			if !matchesFilter(value, f) {
				matches = false
				break
			}
		}
		if matches {
			filtered = append(filtered, r)
		}
	}
	result := QueryResult{Records: []Record{}, Groups: []Object{}, Total: len(filtered)}
	limit := q.Limit
	if limit == 0 {
		limit = 100
	}
	if len(q.Metrics) > 0 {
		groups := aggregate(q, filtered)
		order(q.Sort, groups, func(g Object, field string) any { return g[field] })
		start := min(q.Offset, len(groups))
		result.Groups = groups[start:min(start+limit, len(groups))]
		return result
	}
	order(q.Sort, filtered, fieldValue)
	start := min(q.Offset, len(filtered))
	result.Records = filtered[start:min(start+limit, len(filtered))]
	return result
}

func fieldValue(r Record, field string) any {
	switch field {
	case "$id":
		return r.ID
	case "$createdAt":
		return r.CreatedAt.UTC().Format(time.RFC3339Nano)
	case "$updatedAt":
		return r.UpdatedAt.UTC().Format(time.RFC3339Nano)
	default:
		return r.Data[field]
	}
}

func order[T any](sort []Sort, items []T, value func(T, string) any) {
	slices.SortStableFunc(items, func(a, b T) int {
		for _, s := range sort {
			cmp := compare(value(a, s.Field), value(b, s.Field))
			if cmp == 0 {
				continue
			}
			if s.Desc {
				return -cmp
			}
			return cmp
		}
		return 0
	})
}

func matchesFilter(value any, f Filter) bool {
	switch f.Op {
	case "exists":
		flag, ok := f.Value.(bool)
		return (value != nil) == (!ok || flag)
	case "in":
		for _, v := range f.Value.([]any) {
			if compare(value, v) == 0 {
				return true
			}
		}
		return false
	case "contains":
		switch v := value.(type) {
		case string:
			search, ok := f.Value.(string)
			return ok && strings.Contains(strings.ToLower(v), strings.ToLower(search))
		case []any:
			for _, element := range v {
				if compare(element, f.Value) == 0 {
					return true
				}
			}
		}
		return false
	}
	cmp := compare(value, f.Value)
	switch f.Op {
	case "eq":
		return cmp == 0
	case "ne":
		return cmp != 0
	}
	if value == nil || f.Value == nil || typeOrder(value) != typeOrder(f.Value) {
		return false
	}
	switch f.Op {
	case "gt":
		return cmp > 0
	case "gte":
		return cmp >= 0
	case "lt":
		return cmp < 0
	case "lte":
		return cmp <= 0
	}
	return false
}

func numeric(v any) (*big.Rat, bool) {
	switch n := v.(type) {
	case json.Number:
		if len(n) > 1000 || strings.ContainsAny(string(n), "eE") && !reasonableExponent(string(n)) {
			return nil, false
		}
		return new(big.Rat).SetString(string(n))
	case int:
		return new(big.Rat).SetInt64(int64(n)), true
	}
	return nil, false
}

func typeOrder(v any) int {
	switch v.(type) {
	case bool:
		return 1
	case json.Number, int:
		return 2
	case string:
		return 3
	case []any:
		return 4
	case map[string]any:
		return 5
	default:
		return 6
	}
}

func compare(a, b any) int {
	if x, ok := numeric(a); ok {
		if y, ok := numeric(b); ok {
			return x.Cmp(y)
		}
	}
	if t := typeOrder(a) - typeOrder(b); t != 0 {
		return t
	}
	if x, ok := a.(string); ok {
		return strings.Compare(x, b.(string))
	}
	return strings.Compare(canonical(a), canonical(b))
}

func canonical(v any) string {
	if n, ok := numeric(v); ok {
		return n.RatString()
	}
	switch item := v.(type) {
	case []any:
		parts := make([]string, len(item))
		for i, v := range item {
			parts[i] = canonical(v)
		}
		b, _ := json.Marshal(parts)
		return "[" + string(b)
	case map[string]any:
		parts := map[string]string{}
		for k, v := range item {
			parts[k] = canonical(v)
		}
		b, _ := json.Marshal(parts)
		return string(b)
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

type accumulator struct {
	count    int
	sum      big.Rat
	min, max *big.Rat
}

func aggregate(q Query, records []Record) []Object {
	type group struct {
		fields  Object
		metrics []accumulator
	}
	groups := map[string]*group{}
	ids := make([]string, 0)
	if len(q.GroupBy) == 0 {
		groups["[]"] = &group{Object{}, make([]accumulator, len(q.Metrics))}
		ids = append(ids, "[]")
	}
	for _, r := range records {
		fields := Object{}
		keys := make([]string, 0, len(q.GroupBy))
		for _, field := range q.GroupBy {
			v := fieldValue(r, field)
			fields[field] = v
			keys = append(keys, canonical(v))
		}
		raw, _ := json.Marshal(keys)
		key := string(raw)
		g := groups[key]
		if g == nil {
			g = &group{fields, make([]accumulator, len(q.Metrics))}
			groups[key] = g
			ids = append(ids, key)
		}
		for i, m := range q.Metrics {
			a := &g.metrics[i]
			v := fieldValue(r, m.Field)
			if m.Op == "count" {
				if m.Field == "" || v != nil {
					a.count++
				}
				continue
			}
			n, ok := numeric(v)
			if !ok {
				continue
			}
			a.count++
			a.sum.Add(&a.sum, n)
			if a.min == nil || n.Cmp(a.min) < 0 {
				a.min = n
			}
			if a.max == nil || n.Cmp(a.max) > 0 {
				a.max = n
			}
		}
	}
	result := make([]Object, 0, len(ids))
	for _, key := range ids {
		g := groups[key]
		for i, m := range q.Metrics {
			a := &g.metrics[i]
			var v *big.Rat
			switch m.Op {
			case "count":
				g.fields[m.As] = a.count
				continue
			case "sum":
				v = &a.sum
			case "avg":
				if a.count > 0 {
					v = new(big.Rat).Quo(&a.sum, new(big.Rat).SetInt64(int64(a.count)))
				}
			case "min":
				v = a.min
			case "max":
				v = a.max
			}
			g.fields[m.As] = nil
			if v != nil {
				precision, exact := v.FloatPrec()
				if !exact {
					precision = 18
				}
				decimal := v.FloatString(precision)
				if precision > 0 {
					decimal = strings.TrimSuffix(strings.TrimRight(decimal, "0"), ".")
				}
				g.fields[m.As] = json.Number(decimal)
			}
		}
		result = append(result, g.fields)
	}
	return result
}
