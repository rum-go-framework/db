package dbtest_test

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/rum-go-framework/db"
	"github.com/rum-go-framework/db/dbtest"
)

func TestNewAppliesMigrationsInOrder(t *testing.T) {
	pool := dbtest.New(t, fstest.MapFS{
		"002_seed.sql":  {Data: []byte("INSERT INTO t (name) VALUES ('a');")},
		"001_table.sql": {Data: []byte("CREATE TABLE t (id serial PRIMARY KEY, name text NOT NULL UNIQUE); CREATE INDEX ON t (name);")},
	})
	ctx := context.Background()

	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM t").Scan(&n); err != nil || n != 1 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
	_, err := pool.Exec(ctx, "INSERT INTO t (name) VALUES ('a')")
	if !errors.Is(db.Classify(err), db.ErrConflict) {
		t.Errorf("err = %v, want ErrConflict", err)
	}
}

func TestSchemasAreIsolated(t *testing.T) {
	m := fstest.MapFS{"001.sql": {Data: []byte("CREATE TABLE iso (id int);")}}
	dbtest.New(t, m)
	dbtest.New(t, m) // would fail with "already exists" if schemas were shared
}
