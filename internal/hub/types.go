package hub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

func Invalid(format string, args ...any) error { return &Error{400, fmt.Sprintf(format, args...)} }
func Missing(message string) error             { return &Error{404, message} }
func Conflict(message string) error            { return &Error{409, message} }

func PublicError(err error) *Error {
	var problem *Error
	if errors.As(err, &problem) {
		return problem
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return &Error{404, "対象が見つかりません"}
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23503":
			return &Error{409, "参照先が存在しないか、他のレコードから参照されています"}
		case "23505":
			return &Error{409, "同じ識別子または値が登録済みです"}
		case "22003", "22P05", "22021", "23514":
			return &Error{400, "保存できない値が含まれています"}
		}
	}
	return &Error{500, "サーバーでエラーが発生しました"}
}

type Object = map[string]any

type Relation struct {
	Field      string            `json:"field"`
	Collection string            `json:"collection"`
	One        bool              `json:"one,omitempty"`
	Label      string            `json:"label,omitempty"`
	OnDelete   string            `json:"onDelete,omitempty"`
	OnUpdate   map[string]string `json:"onUpdate,omitempty"`
	Many       bool              `json:"many,omitempty"`
}

type Definition struct {
	Schema    Object     `json:"schema"`
	Unique    [][]string `json:"unique,omitempty"`
	Relations []Relation `json:"relations,omitempty"`
}

type CollectionInput struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Definition
}

type Collection struct {
	CollectionInput
	Version   int       `json:"version"`
	Count     int       `json:"count"`
	CreatedAt time.Time `json:"createdAt"`
}

type Version struct {
	Version int `json:"version"`
	Definition
	CreatedAt time.Time `json:"createdAt"`
}

type Record struct {
	ID         string    `json:"id"`
	Collection string    `json:"collection"`
	Version    int       `json:"version"`
	Revision   int       `json:"revision"`
	Data       Object    `json:"data"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type RecordInput struct {
	ID       string   `json:"id,omitempty"`
	Revision int      `json:"revision,omitempty"`
	Data     Object   `json:"data"`
	Match    []string `json:"match,omitempty"`
}

type Operation struct {
	Action string `json:"action"`
	RecordInput
}

type Store struct {
	Pool     *pgxpool.Pool
	Outbound *Outbound
}

func (s *Store) Mutate(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Serializes uniqueness checks, schema changes, and publication of SSE IDs.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(81744631)`); err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func ValidSlug(s string) bool { return slugPattern.MatchString(s) }

func Token() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func id() string { return Token()[:24] }
