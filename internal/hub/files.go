package hub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const PartSize = 1 << 20
const MaxFileSize = 5000000000

type File struct {
	ID   string `json:"fileId"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Mime string `json:"mime"`
}
type Upload struct {
	File
	Parts    map[int]string `json:"parts"`
	Complete bool           `json:"complete"`
}

func (s *Store) StartUpload(ctx context.Context, owner string, f File) (Upload, error) {
	u := Upload{File: f, Parts: map[int]string{}}
	if !ValidSlug(f.ID) || len(f.ID) < 24 || f.Size < 0 || f.Size > MaxFileSize || strings.TrimSpace(f.Name) == "" || len(f.Name) > 512 || strings.ContainsAny(f.Name, "/\\\r\n\x00") {
		return u, Invalid("ファイル名、識別子またはサイズを確認してください（最大5 GB）")
	}
	err := s.Mutate(ctx, func(tx pgx.Tx) error {
		var name string
		var size int64
		err := tx.QueryRow(ctx, "SELECT name,size,mime,complete FROM attachments WHERE id=$1 AND owner_id=$2 FOR UPDATE", f.ID, owner).Scan(&name, &size, &u.Mime, &u.Complete)
		if errors.Is(err, pgx.ErrNoRows) {
			var count int
			var total int64
			if err = tx.QueryRow(ctx, "SELECT count(*),coalesce(sum(size),0) FROM attachments WHERE NOT complete").Scan(&count, &total); err != nil {
				return err
			}
			if count >= 32 || total+f.Size > 10000000000 {
				return Conflict("未完了のアップロードが上限に達しました")
			}
			_, err = tx.Exec(ctx, "INSERT INTO attachments(id,owner_id,name,size) VALUES($1,$2,$3,$4)", f.ID, owner, f.Name, f.Size)
			return err
		}
		if err != nil {
			return err
		}
		if name != f.Name || size != f.Size {
			return Conflict("再開元のファイルが異なります")
		}
		rows, err := tx.Query(ctx, "SELECT part,digest FROM attachment_chunks WHERE file_id=$1", f.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var i int
			var digest string
			if err = rows.Scan(&i, &digest); err != nil {
				return err
			}
			u.Parts[i] = digest
		}
		return rows.Err()
	})
	return u, err
}

func (s *Store) PutPart(ctx context.Context, owner, id string, index int, digest string, content []byte) error {
	sum := sha256.Sum256(content)
	if index < 0 || index >= MaxFileSize/PartSize+1 || len(content) == 0 || hex.EncodeToString(sum[:]) != digest {
		return Invalid("分割番号またはSHA-256が不正です")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var size int64
	if err = tx.QueryRow(ctx, "UPDATE attachments SET touched_at=now() WHERE id=$1 AND owner_id=$2 AND NOT complete RETURNING size", id, owner).Scan(&size); err != nil {
		return err
	}
	if int64(len(content)) != min(int64(PartSize), size-int64(index)*PartSize) {
		return Invalid("分割サイズが不正です")
	}
	tag, err := tx.Exec(ctx, `INSERT INTO attachment_chunks(file_id,part,digest,content) VALUES($1,$2,$3,$4)
 ON CONFLICT(file_id,part) DO UPDATE SET digest=excluded.digest WHERE attachment_chunks.digest=excluded.digest`, id, index, digest, content)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return Conflict("再送内容が一致しません")
	}
	return tx.Commit(ctx)
}

func (s *Store) CompleteFile(ctx context.Context, owner, id string) (File, error) {
	f := File{ID: id}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return f, err
	}
	defer tx.Rollback(ctx)
	var done bool
	if err = tx.QueryRow(ctx, "SELECT name,size,mime,complete FROM attachments WHERE id=$1 AND owner_id=$2 FOR UPDATE", id, owner).Scan(&f.Name, &f.Size, &f.Mime, &done); err != nil || done {
		return f, err
	}
	var count int64
	var head []byte
	if err = tx.QueryRow(ctx, `SELECT count(*),coalesce((SELECT substring(content FROM 1 FOR 512) FROM attachment_chunks WHERE file_id=$1 AND part=0),''::bytea) FROM attachment_chunks WHERE file_id=$1`, id).Scan(&count, &head); err != nil {
		return f, err
	}
	if count != (f.Size+PartSize-1)/PartSize {
		return f, Conflict("未受信の部分があります")
	}
	f.Mime = http.DetectContentType(head)
	if _, err = tx.Exec(ctx, "UPDATE attachments SET complete=true,mime=$2,touched_at=now() WHERE id=$1", id, f.Mime); err != nil {
		return f, err
	}
	return f, tx.Commit(ctx)
}

func (f File) Image() bool {
	switch f.Mime {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	}
	return false
}

func readFile(ctx context.Context, db resourceReader, id string) (File, error) {
	f := File{ID: id}
	err := db.QueryRow(ctx, "SELECT name,size,mime FROM attachments WHERE id=$1 AND complete", id).Scan(&f.Name, &f.Size, &f.Mime)
	return f, err
}

func validateFiles(ctx context.Context, db resourceReader, schema, row Object) error {
	props, _ := schema["properties"].(Object)
	for key, v := range props {
		field, _ := v.(Object)
		kind, _ := field["x-attachment"].(string)
		if kind == "" || row[key] == nil {
			continue
		}
		obj, _ := row[key].(Object)
		id, _ := obj["fileId"].(string)
		f, err := readFile(ctx, db, id)
		if err != nil {
			return err
		}
		if kind == "image" && !f.Image() {
			return Invalid("%s は JPEG、PNG、GIF、WebP を指定してください", key)
		}
		row[key] = Object{"fileId": f.ID, "name": f.Name, "size": f.Size, "mime": f.Mime}
	}
	return nil
}

// Read a single chunk at a time, even for range requests and multi-GB downloads.
type fileReader struct {
	ctx   context.Context
	store *Store
	file  File
	pos   int64
	part  int64
	data  []byte
}

func (s *Store) OpenFile(ctx context.Context, id string) (File, io.ReadSeeker, error) {
	f, err := readFile(ctx, s.Pool, id)
	return f, &fileReader{ctx: ctx, store: s, file: f, part: -1}, err
}

func (r *fileReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.pos
	case io.SeekEnd:
		offset += r.file.Size
	default:
		return 0, io.ErrUnexpectedEOF
	}
	if offset < 0 {
		return 0, io.ErrUnexpectedEOF
	}
	r.pos = offset
	return offset, nil
}

func (r *fileReader) Read(dst []byte) (int, error) {
	if r.pos >= r.file.Size {
		return 0, io.EOF
	}
	p := r.pos / PartSize
	if p != r.part {
		if err := r.store.Pool.QueryRow(r.ctx, "SELECT content FROM attachment_chunks WHERE file_id=$1 AND part=$2", r.file.ID, p).Scan(&r.data); err != nil {
			return 0, err
		}
		r.part = p
	}
	if r.pos%PartSize >= int64(len(r.data)) {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(dst, r.data[r.pos%PartSize:])
	r.pos += int64(n)
	return n, nil
}

func (s *Store) ExpireUploads(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		_, _ = s.Pool.Exec(ctx, "DELETE FROM attachments WHERE NOT complete AND touched_at<now()-interval '24 hours'")
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
