// Package storage owns the Postgres pool and the test-side migration helper.
package storage

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool opens a pgx pool for dsn and verifies connectivity.
//
// Contract (PR-02 — you implement):
//   - pgxpool.New(ctx, dsn); wrap the error.
//   - pool.Ping(ctx); on failure, pool.Close() THEN return the wrapped error
//     (never leak a pool). Both calls must honour ctx cancellation.
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	panic("TODO(PR-02): open pool, ping with ctx, close on failure")
}
