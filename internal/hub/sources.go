package hub

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxSourceBytes = 16 << 20
const maxSourceRows = 10000

// DSN and bearer credentials are only accepted from the server environment.
type Source struct {
	Slug    string `json:"slug"`
	Format  string `json:"format"`
	URL     string `json:"url,omitempty"`
	FileID  string `json:"fileId,omitempty"`
	Path    string `json:"path,omitempty"`
	Managed bool   `json:"managed,omitempty"`
}
type privateSource struct {
	Source
	DSN    string `json:"dsn"`
	Schema string `json:"schema"`
	Table  string `json:"table"`
	Bearer string `json:"bearer"`
}

func serverSources() (map[string]privateSource, error) {
	out := map[string]privateSource{}
	raw := os.Getenv("HUB_DATA_SOURCES")
	if raw != "" && json.Unmarshal([]byte(raw), &out) != nil {
		return nil, Invalid("HUB_DATA_SOURCES の形式を確認してください")
	}
	for id, s := range out {
		if !ValidSlug(id) || !slices.Contains([]string{"json", "csv", "postgres"}, s.Format) {
			return nil, Invalid("外部データソースの識別子または形式が不正です")
		}
	}
	return out, nil
}

func (s *Store) Sources(ctx context.Context) ([]Source, error) {
	configured, err := serverSources()
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, "SELECT slug,format FROM external_sources ORDER BY slug")
	if err != nil {
		return nil, err
	}
	result := []Source{}
	defer rows.Close()
	for rows.Next() {
		var src Source
		if err = rows.Scan(&src.Slug, &src.Format); err != nil {
			return nil, err
		}
		if _, ok := configured[src.Slug]; !ok {
			result = append(result, src)
		}
	}
	for id, source := range configured {
		result = append(result, Source{Slug: id, Format: source.Format, Managed: true})
	}
	return result, rows.Err()
}

func (s *Store) ChangeSource(ctx context.Context, actor string, src Source, remove bool) error {
	cfg, err := serverSources()
	if err != nil {
		return err
	}
	if _, ok := cfg[src.Slug]; ok || !ValidSlug(src.Slug) {
		return Invalid("このデータソース識別子は使用できません")
	}
	return s.Mutate(ctx, func(tx pgx.Tx) error {
		if remove {
			var used bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM resources WHERE definition->'query'->>'collection'=$1 OR definition->'widgets' @> jsonb_build_array(jsonb_build_object('query',jsonb_build_object('collection',$1::text))))`, "@"+src.Slug).Scan(&used); err != nil {
				return err
			}
			if used {
				return Conflict("使用中のデータソースです")
			}
			if _, err := tx.Exec(ctx, "DELETE FROM external_sources WHERE slug=$1", src.Slug); err != nil {
				return err
			}
			return audit(ctx, tx, actor, "source.delete", src.Slug)
		}
		if (src.Format != "csv" && src.Format != "json") || (src.FileID == "") == (src.URL == "") || len(src.Path) > 256 {
			return Invalid("CSV/JSON と URL またはファイルを指定してください")
		}
		if src.URL != "" {
			u, e := s.Outbound.URL(src.URL)
			if e != nil || u.Scheme != "https" {
				return Invalid("HTTPS URL を指定してください")
			}
		} else {
			f, e := readFile(ctx, tx, src.FileID)
			if e != nil {
				return e
			}
			if f.Size > maxSourceBytes {
				return Invalid("データソースは16 MiBまでです")
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO external_sources(slug,format,url,file_id,data_path) VALUES($1,$2,$3,nullif($4,''),$5)
 ON CONFLICT(slug) DO UPDATE SET format=excluded.format,url=excluded.url,file_id=excluded.file_id,data_path=excluded.data_path`, src.Slug, src.Format, src.URL, src.FileID, src.Path)
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "source.save", src.Slug)
	})
}

func checkSource(ctx context.Context, db resourceReader, id string) error {
	cfg, err := serverSources()
	if err != nil {
		return err
	}
	if _, ok := cfg[id]; ok {
		return nil
	}
	var n int
	return db.QueryRow(ctx, "SELECT 1 FROM external_sources WHERE slug=$1", id).Scan(&n)
}

func (s *Store) externalQuery(ctx context.Context, q Query) (QueryResult, error) {
	var empty QueryResult
	if err := q.Validate(); err != nil {
		return empty, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cfg, err := serverSources()
	if err != nil {
		return empty, err
	}
	id := strings.TrimPrefix(q.Collection, "@")
	src, found := cfg[id]
	if !found {
		err = s.Pool.QueryRow(ctx, "SELECT format,url,coalesce(file_id,''),data_path FROM external_sources WHERE slug=$1", id).Scan(&src.Format, &src.URL, &src.FileID, &src.Path)
		if err != nil {
			return empty, err
		}
	}
	var data []Object
	if src.Format == "postgres" {
		data, err = postgresRows(ctx, src)
		if err != nil {
			return empty, Invalid("外部 PostgreSQL の接続、権限、件数またはサイズを確認してください")
		}
	} else {
		var reader io.Reader
		if src.URL != "" {
			u, e := s.Outbound.URL(src.URL)
			if e != nil || u.Scheme != "https" {
				return empty, Invalid("HTTPS URL が必要です")
			}
			req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
			if e != nil {
				return empty, Invalid("URL が不正です")
			}
			if src.Bearer != "" {
				req.Header.Set("Authorization", "Bearer "+src.Bearer)
			}
			res, e := s.Outbound.Client.Do(req)
			if e != nil {
				return empty, Invalid("外部データを取得できませんでした")
			}
			defer res.Body.Close()
			if res.StatusCode/100 != 2 {
				return empty, Invalid("外部 API が HTTP %d を返しました", res.StatusCode)
			}
			reader = res.Body
		} else {
			if src.FileID == "" {
				return empty, Invalid("接続先を設定してください")
			}
			_, file, e := s.OpenFile(ctx, src.FileID)
			if e != nil {
				return empty, e
			}
			reader = file
		}
		raw, e := ReadBounded(reader, maxSourceBytes)
		if e != nil {
			return empty, e
		}
		data, err = decodeSource(src.Source, raw)
		if err != nil {
			return empty, err
		}
	}
	if len(data) > maxSourceRows {
		return empty, Invalid("外部データは10,000行までです")
	}
	rows := make([]Record, len(data))
	for i, row := range data {
		rows[i] = Record{Collection: q.Collection, ID: "row-" + strconv.Itoa(i+1), Data: row}
	}
	return evaluateRows(ctx, nil, q, rows)
}

func decodeSource(src Source, raw []byte) ([]Object, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	out := []Object{}
	if src.Format == "csv" {
		r := csv.NewReader(bytes.NewReader(raw))
		keys, err := r.Read()
		if err != nil || len(keys) > 512 {
			return nil, Invalid("CSVの列名が必要です")
		}
		for i, key := range keys {
			if key == "" || slices.Contains(keys[:i], key) {
				return nil, Invalid("CSVの列名の空欄・重複を確認してください")
			}
		}
		for {
			fields, e := r.Read()
			if e == io.EOF {
				break
			}
			if e != nil {
				return nil, Invalid("CSVを読み取れません")
			}
			if (len(out)+1)*len(keys) > 250000 || len(out) >= maxSourceRows {
				return nil, Invalid("CSVが行数またはセル数の上限を超えました")
			}
			row := Object{}
			for i, k := range keys {
				row[k] = fields[i]
			}
			out = append(out, row)
		}
		return out, nil
	}
	var data any
	if !json.Valid(raw) || jsonValue(raw, &data) != nil {
		return nil, Invalid("JSONを読み取れません")
	}
	if src.Path != "" {
		for _, k := range strings.Split(src.Path, ".") {
			obj, _ := data.(Object)
			data = obj[k]
		}
	}
	if obj, ok := data.(Object); ok {
		return []Object{obj}, nil
	}
	list, ok := data.([]any)
	if !ok {
		return nil, Invalid("JSON の配列またはオブジェクトを指定してください")
	}
	for _, v := range list {
		row, ok := v.(Object)
		if !ok {
			return nil, Invalid("JSON の各行にはオブジェクトが必要です")
		}
		out = append(out, row)
	}
	return out, nil
}

func postgresRows(ctx context.Context, src privateSource) ([]Object, error) {
	if src.DSN == "" || src.Table == "" {
		return nil, Invalid("DSN とテーブル名が必要です")
	}
	if src.Schema == "" {
		src.Schema = "public"
	}
	conn, err := pgx.Connect(ctx, src.DSN)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	table := pgx.Identifier{src.Schema, src.Table}.Sanitize()
	rows, err := tx.Query(ctx, "SELECT row_to_json(t) FROM "+table+" AS t LIMIT $1", maxSourceRows+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Object{}
	size := 0
	for rows.Next() {
		var raw []byte
		var row Object
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		size += len(raw)
		if size > maxSourceBytes || jsonValue(raw, &row) != nil {
			return nil, Invalid("データが大きすぎるか形式が無効です")
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
