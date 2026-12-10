package testutil

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)



func DB (t * testing.T) *pgxpool.Pool {
	t.Helper()
	panic("PR-02 - start container once, migrate, truncate-all, return shared pool")
}

