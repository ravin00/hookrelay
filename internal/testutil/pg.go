// Package testutil gives tests a real Postgres to run against — no mocks.
package testutil

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DB returns a shared pool with a migrated, empty schema.
//
// Contract (PR-02 — you implement):
//   - Start ONE postgres:17 testcontainer per test binary (sync.Once):
//     postgres.Run(ctx, "postgres:17", postgres.WithDatabase/Username/Password,
//     testcontainers.WithWaitStrategy(wait.ForListeningPort("5432/tcp"))).
//     (This import adds the testcontainers deps — run `go get` / `go mod tidy` then.)
//   - dsn := container.ConnectionString(ctx, "sslmode=disable"); pool := storage.NewPool(...).
//   - storage.ApplyMigrations(ctx, pool, migrationsDir()), where migrationsDir is
//     resolved from runtime.Caller(0) -> ../../migrations (works from any package).
//   - On every call, TRUNCATE all public tables RESTART IDENTITY CASCADE, then
//     return the shared pool. Ryuk reaps the container at process exit.
//   - Isolation = truncate-all; if you ever need t.Parallel(), switch to schema-per-test.
func DB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	panic("TODO(PR-02): start container once, migrate, truncate-all, return shared pool")
}
