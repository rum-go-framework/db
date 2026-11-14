package db_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/rum-go-framework/db"
)

func TestOpenAndClassify(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set: integration test skipped")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn, db.WithMaxConns(2), db.WithTracer(db.NewQueryLogger(slog.Default(), time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if got := pool.Config().MaxConns; got != 2 {
		t.Errorf("MaxConns = %d, want 2", got)
	}

	var x int
	err = db.Classify(pool.QueryRow(ctx, "SELECT 1 WHERE false").Scan(&x))
	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestOpenBadDSN(t *testing.T) {
	if _, err := db.Open(context.Background(), "://nope"); err == nil {
		t.Fatal("want error")
	}
}
