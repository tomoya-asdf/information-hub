package db

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	conn := stdlib.OpenDBFromPool(pool)
	defer conn.Close()
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		pool.Close()
		return nil, err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err == nil {
		_, err = provider.Up(ctx)
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
