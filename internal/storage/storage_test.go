package storage_test

import (
	"context"
	"testing"

	"github.com/ravin00/hookrelay/internal/testutil"
)

// RED until testutil.DB, storage.NewPool, and storage.ApplyMigrations are implemented.

// Exercises the whole harness: container start, migrations applied, pool usable.
func TestMigrationsApplied(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()

	for _, table := range []string{"tenants", "endpoints", "events", "outbox", "attempts"} {
		var exists bool
		err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname='public' AND tablename=$1)`,
			table).Scan(&exists)
		if err != nil {
			t.Fatalf("check %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %q missing after migrations", table)
		}
	}

	var hasIdx bool
	if err := pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname='outbox_claim_idx')`).
		Scan(&hasIdx); err != nil {
		t.Fatalf("check index: %v", err)
	}
	if !hasIdx {
		t.Error("outbox_claim_idx missing after migrations")
	}
}

// Proves truncate-isolation: a row inserted in one test is gone by the next DB(t) call.
func TestIsolationA(t *testing.T) {
	pool := testutil.DB(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO tenants (name) VALUES ('leak')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
}

func TestIsolationB(t *testing.T) {
	pool := testutil.DB(t)
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM tenants`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("expected clean tenants table, found %d rows (isolation broken)", n)
	}
}
