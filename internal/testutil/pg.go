// Package testutil gives tests a real Postgres to run against — no mocks.
//
// DB(t) starts ONE postgres:17 container per test binary (lazily, via sync.Once),
// applies migrations/, and hands back a shared pool with all tables truncated so
// each test starts clean. The container is reaped by testcontainers' Ryuk when
// the test process exits.
//
// Isolation: truncate-all (simple, fast). If parallel tests ever collide, switch
// DB to create a schema per test instead — the call sites won't change.
package testutil

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/ravin00/hookrelay/internal/storage"
)

var (
	once   sync.Once
	shared *pgxpool.Pool
	setErr error
)

// DB returns a shared pool with a migrated, empty schema.
func DB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	once.Do(start)
	if setErr != nil {
		t.Fatalf("testutil: %v", setErr)
	}
	truncateAll(t, shared)
	return shared
}

func start() {
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:17",
		postgres.WithDatabase("hookrelay"),
		postgres.WithUsername("hookrelay"),
		postgres.WithPassword("hookrelay"),
		testcontainers.WithWaitStrategy(
			wait.ForListeningPort("5432/tcp"),
		),
	)
	if err != nil {
		setErr = err
		return
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		setErr = err
		return
	}
	pool, err := storage.NewPool(ctx, dsn)
	if err != nil {
		setErr = err
		return
	}
	if err := storage.ApplyMigrations(ctx, pool, migrationsDir()); err != nil {
		setErr = err
		return
	}
	shared = pool
}

// truncateAll empties every base table in the public schema (CASCADE + RESTART
// IDENTITY), so tests don't depend on each other's rows.
func truncateAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx,
		`SELECT tablename FROM pg_tables WHERE schemaname = 'public'`)
	if err != nil {
		t.Fatalf("testutil: list tables: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatalf("testutil: scan table name: %v", err)
		}
		tables = append(tables, `"`+name+`"`)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("testutil: iterate tables: %v", err)
	}
	if len(tables) == 0 {
		return
	}
	stmt := "TRUNCATE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE"
	if _, err := pool.Exec(ctx, stmt); err != nil {
		t.Fatalf("testutil: truncate: %v", err)
	}
}

// migrationsDir resolves <repo>/migrations from this file's location, so it works
// regardless of which package's tests are running.
func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "migrations")
}
