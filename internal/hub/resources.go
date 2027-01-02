package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Widget struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	X          int    `json:"x"`
	Y          int    `json:"y"`
	W          int    `json:"w"`
	H          int    `json:"h"`
	Collection string `json:"collection,omitempty"`
	SavedQuery string `json:"savedQuery,omitempty"`
	Query      *Query `json:"query,omitempty"`
	Options    Object `json:"options,omitempty"`
}
type Page struct {
	Designer    Object   `json:"designer,omitempty"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Widgets     []Widget `json:"widgets"`
}
type SavedQuery struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Query Query  `json:"query"`
}
type Dataset struct {
	Collection string        `json:"collection"`
	Records    []RecordInput `json:"records"`
}
type Bundle struct {
	Format      int               `json:"format"`
	Collections []CollectionInput `json:"collections,omitempty"`
	Queries     []SavedQuery      `json:"queries,omitempty"`
	Pages       []Page            `json:"pages,omitempty"`
	Data        []Dataset         `json:"data,omitempty"`
	Templates   []Template        `json:"templates,omitempty"`
	Settings    *Settings         `json:"settings,omitempty"`
}
type Template struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Instructions string   `json:"instructions,omitempty"`
	SetupSteps   []string `json:"setupSteps,omitempty"`
	Bundle       Bundle   `json:"bundle"`
	Workflow     string   `json:"workflow,omitempty"`
}
type Settings struct {
	N8NURL string `json:"n8nUrl"`
}

type resourceReader interface {
	recordReader
	QueryRow(context.Context, string, ...any) pgx.Row
}

func resources[T any](ctx context.Context, db resourceReader, kind string) ([]T, error) {
	rows, err := db.Query(ctx, `SELECT definition FROM resources WHERE kind=$1 ORDER BY display_order,slug`, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (T, error) {
		var result T
		var raw []byte
		if err := row.Scan(&raw); err != nil {
			return result, err
		}
		return result, jsonValue(raw, &result)
	})
}

func loadResource[T any](ctx context.Context, db resourceReader, kind, slug string) (T, error) {
	var raw []byte
	var result T
	if err := db.QueryRow(ctx, `SELECT definition FROM resources WHERE kind=$1 AND slug=$2`, kind, slug).Scan(&raw); err != nil {
		return result, err
	}
	return result, jsonValue(raw, &result)
}

func (s *Store) Pages(ctx context.Context) ([]Page, error) {
	return resources[Page](ctx, s.Pool, "pages")
}
func (s *Store) Page(ctx context.Context, slug string) (Page, error) {
	return loadResource[Page](ctx, s.Pool, "pages", slug)
}

func (s *Store) SaveMCPPage(ctx context.Context, actor string, value Page, observed *Page) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		current, err := loadResource[Page](ctx, tx, "pages", value.Slug)
		if observed == nil {
			if err == nil {
				return Conflict("Dashboard slug already exists")
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		} else {
			if err != nil {
				return err
			}
			before, _ := json.Marshal(observed)
			actual, _ := json.Marshal(current)
			if !bytes.Equal(before, actual) {
				return Conflict("Dashboard changed. Reload its definition before retrying.")
			}
		}
		if err := saveResource(ctx, tx, "pages", value.Slug, value); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "pages.save", value.Slug)
	})
}

func (s *Store) Queries(ctx context.Context) ([]SavedQuery, error) {
	return resources[SavedQuery](ctx, s.Pool, "queries")
}
func (s *Store) SavedQuery(ctx context.Context, slug string) (SavedQuery, error) {
	return loadResource[SavedQuery](ctx, s.Pool, "queries", slug)
}
func (s *Store) Templates(ctx context.Context) ([]Template, error) {
	defined, err := resources[Template](ctx, s.Pool, "templates")
	if err != nil {
		return nil, err
	}
	return append(StandardTemplates(), defined...), nil
}
func (s *Store) Template(ctx context.Context, slug string) (Template, error) {
	for _, t := range StandardTemplates() {
		if t.Slug == slug {
			return t, nil
		}
	}
	return loadResource[Template](ctx, s.Pool, "templates", slug)
}

func (s *Store) SaveResource(ctx context.Context, actor, kind, slug string, value any) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		if err := saveResource(ctx, tx, kind, slug, value); err != nil {
			return err
		}
		return audit(ctx, tx, actor, kind+".save", slug)
	})
}

func saveResource(ctx context.Context, tx pgx.Tx, kind, slug string, value any) error {
	if !ValidSlug(slug) {
		return Invalid("識別子は 1〜64 文字の英小文字、数字、ハイフン、アンダースコアを使用してください")
	}
	switch v := value.(type) {
	case Page:
		upgradeWidgets(&v)
		v.Slug = slug
		if !validateName(v.Name) || len(v.Widgets) > 50 || len(v.Description) > 5000 {
			return Invalid("ページの名前、説明、またはウィジェット数が無効です")
		}
		if v.Widgets == nil {
			v.Widgets = []Widget{}
		}
		if source, _ := v.Designer["collection"].(string); source != "" {
			if err := requireCollection(ctx, tx, source); err != nil {
				return err
			}
		}
		if err := validatePage(v); err != nil {
			return err
		}
		ids := map[string]bool{}
		for _, w := range v.Widgets {
			if !ValidSlug(w.ID) || ids[w.ID] || !slices.Contains([]string{"table", "chart", "map", "timeline", "stat", "markdown", "form", "activity", "tabs", "group", "split", "modal", "accordion", "wizard", "responsive", "cards", "tree", "kanban", "gantt", "pivot", "gauge", "graph", "gallery", "scatter", "heatmap", "combo", "list", "date", "text", "number", "checkbox", "button", "subform", "formula"}, w.Type) || w.X < 0 || w.X > 11 || w.Y < 0 || w.Y > 500 || w.W < 1 || w.W > 12-w.X || w.H < 1 || w.H > 30 {
				return Invalid("ウィジェットの種類、配置、または識別子が無効です")
			}
			ids[w.ID] = true
			if lookup, _ := w.Options["lookup"].(string); lookup != "" {
				if err := requireCollection(ctx, tx, lookup); err != nil {
					return err
				}
			}
			if w.Type == "date" && (w.Collection != "" || w.SavedQuery != "" || w.Query != nil) {
				return Invalid("日付選択にはデータソースを指定できません")
			}
			if (w.Type == "form" || w.Type == "activity") && (w.Collection == "" || w.Query != nil || w.SavedQuery != "") {
				return Invalid("フォーム・カウンター・活動カレンダーには対象コレクションだけを指定してください")
			}
			if w.SavedQuery != "" {
				if _, err := loadResource[SavedQuery](ctx, tx, "queries", w.SavedQuery); err != nil {
					return err
				}
			}
			if w.Collection != "" {
				if err := requireCollection(ctx, tx, w.Collection); err != nil {
					return err
				}
			}
			if w.Query != nil {
				if err := checkQuery(ctx, tx, *w.Query); err != nil {
					return err
				}
			}
		}
		value = v
	case SavedQuery:
		v.Slug = slug
		if !validateName(v.Name) {
			return Invalid("クエリの名前を入力してください")
		}
		if err := checkQuery(ctx, tx, v.Query); err != nil {
			return err
		}
		value = v
	case Template:
		for i := range v.Bundle.Pages {
			upgradeWidgets(&v.Bundle.Pages[i])
		}
		v.Slug = slug
		if !validateName(v.Name) || v.Bundle.Format != 1 || len(v.Bundle.Data) > 0 || len(v.Bundle.Templates) > 0 || v.Bundle.Settings != nil {
			return Invalid("テンプレートにはコレクション、クエリ、ページだけを含めてください")
		}
		for _, standard := range StandardTemplates() {
			if standard.Slug == slug {
				return Conflict("標準テンプレートの識別子は予約されています")
			}
		}
		if v.Workflow != "" && findTemplateSource(v.Workflow) == nil {
			return Invalid("ワークフローの種類を確認してください")
		}
		if err := validateTemplate(v.Bundle, v.Workflow); err != nil {
			return err
		}
		value = v
	default:
		return Invalid("リソースの種類が無効です")
	}
	_, err := tx.Exec(ctx, `INSERT INTO resources(kind,slug,definition) VALUES($1,$2,$3) ON CONFLICT(kind,slug) DO UPDATE SET definition=excluded.definition`, kind, slug, value)
	return err
}

func validateTemplate(b Bundle, automation string) error {
	collections := map[string]bool{}
	queries := map[string]bool{}
	for _, c := range b.Collections {
		if !ValidSlug(c.Slug) || collections[c.Slug] || !validateName(c.Name) {
			return Invalid("テンプレート内のコレクション識別子か名前が無効です")
		}
		if _, err := compile(c.Definition); err != nil {
			return err
		}
		collections[c.Slug] = true
	}
	if automation != "" && !collections[automation] {
		return Invalid("ワークフローの対象コレクション %q を含めてください", automation)
	}
	for _, c := range b.Collections {
		for _, r := range c.Relations {
			if !collections[r.Collection] {
				return Invalid("依存コレクション %q を含めてください", r.Collection)
			}
		}
	}
	for _, q := range b.Queries {
		if !ValidSlug(q.Slug) || queries[q.Slug] || !validateName(q.Name) || (!collections[q.Query.Collection] && !strings.HasPrefix(q.Query.Collection, "@")) {
			return Invalid("テンプレート内のクエリまたは依存コレクションを確認してください")
		}
		if err := q.Query.Validate(); err != nil {
			return err
		}
		for _, src := range q.Query.Sources() {
			if !collections[src] && !strings.HasPrefix(src, "@") {
				return Invalid("クエリの参照先を含めてください")
			}
		}
		queries[q.Slug] = true
	}
	for _, page := range b.Pages {
		upgradeWidgets(&page)
		if err := validatePage(page); err != nil {
			return err
		}
		if source, _ := page.Designer["collection"].(string); source != "" && !collections[source] {
			return Invalid("フォームの入力先を含めてください")
		}
		for _, w := range page.Widgets {
			if source, _ := w.Options["lookup"].(string); source != "" && !collections[source] {
				return Invalid("参照先を含めてください")
			}
			if w.Query != nil {
				for _, src := range w.Query.Sources() {
					if !collections[src] && !strings.HasPrefix(src, "@") {
						return Invalid("クエリの参照先を含めてください")
					}
				}
			}
			if w.Collection != "" && !collections[w.Collection] || w.SavedQuery != "" && !queries[w.SavedQuery] {
				return Invalid("ウィジェットに必要なコレクションと保存済みクエリを含めてください")
			}
		}
	}
	return nil
}

func requireCollection(ctx context.Context, db resourceReader, slug string) error {
	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM collections WHERE slug=$1)`, slug).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return Missing("コレクションが見つかりません: " + slug)
	}
	return nil
}
func checkQuery(ctx context.Context, db resourceReader, q Query) error {
	if err := q.Validate(); err != nil {
		return err
	}
	if strings.HasPrefix(q.Collection, "@") {
		return checkSource(ctx, db, q.Collection[1:])
	}
	for _, slug := range q.Sources() {
		if err := requireCollection(ctx, db, slug); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteResource(ctx context.Context, actor, kind, slug string) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		if kind == "queries" {
			var used bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM resources r WHERE kind='pages' AND EXISTS(SELECT FROM jsonb_array_elements(r.definition->'widgets') w WHERE w->>'savedQuery'=$1))`, slug).Scan(&used); err != nil {
				return err
			}
			if used {
				return Conflict("ページで使用中のクエリです")
			}
		}
		result, err := tx.Exec(ctx, `DELETE FROM resources WHERE kind=$1 AND slug=$2`, kind, slug)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return Missing("リソースが見つかりません")
		}
		return audit(ctx, tx, actor, kind+".delete", slug)
	})
}

func (s *Store) Reorder(ctx context.Context, actor, kind string, slugs []string) error {
	if kind != "collections" && kind != "pages" && kind != "queries" {
		return Invalid("並び替えの対象が無効です")
	}
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		// Reject incomplete or stale lists, including duplicates, before committing.
		var count int
		if err := tx.QueryRow(ctx, `SELECT CASE WHEN $1::text='collections' THEN (SELECT count(*) FROM collections)
			ELSE (SELECT count(*) FROM resources WHERE kind=$1) END`, kind).Scan(&count); err != nil {
			return err
		}
		if count != len(slugs) {
			return Conflict("一覧を再読み込みしてください")
		}
		query := `UPDATE resources r SET display_order=p.pos FROM unnest($1::text[]) WITH ORDINALITY p(slug,pos)
			WHERE r.slug=p.slug AND r.kind=$2`
		args := []any{slugs, kind}
		if kind == "collections" {
			query = `UPDATE collections c SET display_order=p.pos FROM unnest($1::text[]) WITH ORDINALITY p(slug,pos)
				WHERE c.slug=p.slug`
			args = args[:1]
		}
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(count) {
			return Conflict("一覧を再読み込みしてください")
		}
		return audit(ctx, tx, actor, kind+".reorder", kind)
	})
}

func (s *Store) Export(ctx context.Context, data bool, sections []string) (Bundle, error) {
	b := Bundle{Format: 1}
	for _, section := range sections {
		if !slices.Contains([]string{"collections", "pages", "queries", "templates", "settings"}, section) {
			return b, Invalid("Export の対象が無効です")
		}
	}
	include := func(section string) bool { return len(sections) == 0 || slices.Contains(sections, section) }
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return b, err
	}
	defer tx.Rollback(ctx)
	if include("collections") {
		rows, err := tx.Query(ctx, selectCollection+` ORDER BY c.display_order,c.slug`)
		if err != nil {
			return b, err
		}
		collections, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Collection, error) { return scanCollection(row) })
		if err != nil {
			return b, err
		}
		for _, c := range collections {
			b.Collections = append(b.Collections, c.CollectionInput)
			if !data {
				continue
			}
			records, err := readRecords(ctx, tx, c.Slug)
			if err != nil {
				return b, err
			}
			dataset := Dataset{Collection: c.Slug, Records: make([]RecordInput, 0, len(records))}
			for _, r := range records {
				dataset.Records = append(dataset.Records, RecordInput{ID: r.ID, Data: r.Data})
			}
			b.Data = append(b.Data, dataset)
		}
	}
	if include("pages") {
		if b.Pages, err = resources[Page](ctx, tx, "pages"); err != nil {
			return b, err
		}
	}
	if include("queries") {
		if b.Queries, err = resources[SavedQuery](ctx, tx, "queries"); err != nil {
			return b, err
		}
	}
	if include("templates") {
		if b.Templates, err = resources[Template](ctx, tx, "templates"); err != nil {
			return b, err
		}
	}
	if include("settings") {
		settings, err := settingsFrom(ctx, tx)
		if err != nil {
			return b, err
		}
		if settings.N8NURL != "" {
			b.Settings = &settings
		}
	}
	return b, tx.Commit(ctx)
}

func (s *Store) Import(ctx context.Context, actor string, b Bundle, replace bool) error {
	if b.Format != 1 {
		return Invalid("Import ファイルの format は 1 にしてください")
	}
	planned := map[string]bool{}
	for _, c := range b.Collections {
		if planned[c.Slug] {
			return Invalid("コレクション識別子が重複しています")
		}
		planned[c.Slug] = true
	}
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		for _, c := range b.Collections {
			old, err := scanCollection(tx.QueryRow(ctx, selectCollection+` WHERE c.slug=$1`, c.Slug))
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			var existing string
			if err == nil {
				if !replace {
					var equivalent bool
					if err = tx.QueryRow(ctx, `SELECT definition=$3::jsonb FROM schema_versions WHERE collection=$1 AND version=$2`, old.Slug, old.Version, c.Definition).Scan(&equivalent); err != nil {
						return err
					}
					if equivalent && old.Name == c.Name && old.Description == c.Description {
						continue
					}
					return Conflict("コレクションが既に存在します: " + c.Slug)
				}
				existing = c.Slug
			}
			if _, err = saveCollection(ctx, tx, existing, c, planned); err != nil {
				return err
			}
		}
		for _, q := range b.Queries {
			if err := importResource(ctx, tx, "queries", q.Slug, q, replace); err != nil {
				return err
			}
		}
		for _, p := range b.Pages {
			p.Widgets = slices.Clone(p.Widgets)
			if p.Widgets == nil {
				p.Widgets = []Widget{}
			}
			if err := importResource(ctx, tx, "pages", p.Slug, p, replace); err != nil {
				return err
			}
		}
		for _, t := range b.Templates {
			if err := importResource(ctx, tx, "templates", t.Slug, t, replace); err != nil {
				return err
			}
		}
		if b.Settings != nil {
			if err := saveSettings(ctx, tx, *b.Settings); err != nil {
				return err
			}
		}
		for _, set := range b.Data {
			c, err := scanCollection(tx.QueryRow(ctx, selectCollection+` WHERE c.slug=$1`, set.Collection))
			if err != nil {
				return err
			}
			schema, err := compile(c.Definition)
			if err != nil {
				return err
			}
			for _, r := range set.Records {
				if r.ID == "" {
					return Invalid("Import レコードには ID が必要です")
				}
				action := "create"
				if replace {
					action = "upsert"
				}
				r.Revision = 0
				r.Match = nil
				record, kind, err := writeRecord(ctx, tx, c, schema, Operation{Action: action, RecordInput: r})
				if err != nil {
					return err
				}
				if err = publish(ctx, tx, kind, c.Slug, record.ID); err != nil {
					return err
				}
			}
		}
		return audit(ctx, tx, actor, "bundle.import", "workspace")
	})
}

func importResource(ctx context.Context, tx pgx.Tx, kind, slug string, value any, replace bool) error {
	if !replace {
		var same bool
		err := tx.QueryRow(ctx, `SELECT definition=$3::jsonb FROM resources WHERE kind=$1 AND slug=$2`, kind, slug, value).Scan(&same)
		if err == nil {
			if same {
				return nil
			}
			return Conflict("識別子が既に使用されています: " + slug)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return saveResource(ctx, tx, kind, slug, value)
}

func settingsFrom(ctx context.Context, db resourceReader) (Settings, error) {
	var in Settings
	err := db.QueryRow(ctx, `SELECT n8n_url FROM integration_settings WHERE id`).Scan(&in.N8NURL)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return in, err
}
func (s *Store) Settings(ctx context.Context) (Settings, error) { return settingsFrom(ctx, s.Pool) }
func (s *Store) SaveSettings(ctx context.Context, actor string, in Settings) error {
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		if err := saveSettings(ctx, tx, in); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "integration.save", "n8n")
	})
}
func saveSettings(ctx context.Context, tx pgx.Tx, in Settings) error {
	if in.N8NURL != "" {
		u, err := parseURL(strings.TrimRight(in.N8NURL, "/"))
		if err != nil || u.Path != "" || u.RawQuery != "" {
			return Invalid("n8n にはオリジン URL を指定してください")
		}
		in.N8NURL = u.String()
	}
	_, err := tx.Exec(ctx, `INSERT INTO integration_settings(id,n8n_url) VALUES(true,$1) ON CONFLICT(id) DO UPDATE SET n8n_url=excluded.n8n_url`, in.N8NURL)
	return err
}

func (t Template) WorkflowJSON(options WorkflowOptions) (json.RawMessage, error) {
	w, err := workflow(t.Workflow, options)
	if err != nil {
		return nil, err
	}
	return json.Marshal(w)
}
