package storage

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)



func ApplyMigrations(ctx context.Context, pool * pgxpool.Pool, dir string) error {
	panic("TODO(PR-02): read sorted *.up.sql and exec each via PgConn().Exec().ReadAll()")
}