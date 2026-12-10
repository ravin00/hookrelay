package storage

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ApplyMigrations runs every *.up.sql in dir, in filename order, against pool.
// TEST helper only (testutil builds a fresh schema); production uses golang-migrate via Docker.
//
// Contract (PR-02 — you implement):
//   - filepath.Glob(dir/"*.up.sql"); error if none; sort.Strings for order.
//   - Acquire one conn from the pool (defer Release).
//   - Each file may hold multiple statements (BEGIN/COMMIT), so run it with the
//     SIMPLE query protocol: conn.Conn().PgConn().Exec(ctx, string(sql)).ReadAll().
//     (pgx's default extended protocol rejects multi-statement SQL.)
func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	panic("TODO(PR-02): read sorted *.up.sql and exec each via PgConn().Exec().ReadAll()")
}
