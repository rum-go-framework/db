// Package dbtest gives integration tests a migrated Postgres schema of their own.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EnvDSN names the environment variable holding the DSN of a disposable
// Postgres server.
const EnvDSN = "TEST_DATABASE_URL"

// New creates a fresh schema on the server named by TEST_DATABASE_URL, applies
// every *.sql file in migrations in lexical order (a nil FS applies none) and
// returns a pool whose search_path is that schema. The schema is dropped when
// the test ends. The test is skipped when the variable is unset.
//
// A schema rather than a database keeps setup cheap and needs no CREATEDB
// privilege; tests must not use schema-qualified names such as public.users.
func New(t testing.TB, migrations fs.FS) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv(EnvDSN)
	if dsn == "" {
		t.Skipf("%s not set: integration test skipped", EnvDSN)
	}
	ctx := context.Background()

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("dbtest: connect: %v", err)
	}
	t.Cleanup(admin.Close)

	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	schema := "dbtest_" + hex.EncodeToString(suffix)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("dbtest: create schema: %v", err)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("dbtest: parse dsn: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("dbtest: create pool: %v", err)
	}
	// Cleanups run LIFO: close the pool first so DROP is not blocked by open
	// sessions, then drop, then close admin.
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("dbtest: drop schema: %v", err)
		}
	})

	if migrations != nil {
		if err := migrate(ctx, pool, migrations); err != nil {
			t.Fatalf("dbtest: %v", err)
		}
	}
	return pool
}

func migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) error {
	files, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return err
	}
	slices.Sort(files)
	for _, f := range files {
		src, err := fs.ReadFile(migrations, f)
		if err != nil {
			return err
		}
		// No arguments means the simple protocol, so a file may hold many statements.
		if _, err := pool.Exec(ctx, string(src)); err != nil {
			return fmt.Errorf("migration %s: %w", f, err)
		}
	}
	return nil
}
