package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ApplyMigrations runs every *.up.sql file in dir, in filename order, against
// the pool. Each file may contain multiple statements (BEGIN/COMMIT), so it is
// executed with the simple query protocol, which allows multi-statement SQL —
// pgx's default extended protocol does not.
//
// This is for TESTS only (testutil builds a fresh schema). It does not track a
// schema_migrations version table; production uses golang-migrate via Docker.
func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.up.sql"))
	if err != nil {
		return fmt.Errorf("storage: glob migrations: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("storage: no *.up.sql files in %s", dir)
	}
	sort.Strings(files)

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("storage: acquire conn: %w", err)
	}
	defer conn.Release()

	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("storage: read %s: %w", f, err)
		}
		if _, err := conn.Conn().PgConn().Exec(ctx, string(sql)).ReadAll(); err != nil {
			return fmt.Errorf("storage: apply %s: %w", filepath.Base(f), err)
		}
	}
	return nil
}
