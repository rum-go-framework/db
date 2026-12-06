package db

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestQueryLogger(t *testing.T) {
	long := time.Now().Add(-time.Second)
	tests := []struct {
		name  string
		start time.Time
		err   error
		slow  time.Duration
		want  string
	}{
		{"fast ok", time.Now(), nil, time.Minute, ""},
		{"slow", long, nil, 100 * time.Millisecond, "slow query"},
		{"slow disabled", long, nil, 0, ""},
		{"error", time.Now(), errors.New("boom"), time.Minute, "query failed"},
		{"no rows ignored", time.Now(), pgx.ErrNoRows, time.Minute, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			q := NewQueryLogger(slog.New(slog.NewTextHandler(&buf, nil)), tt.slow)
			q.end(context.Background(), tt.start, "SELECT 1", tt.err)
			if tt.want == "" && buf.Len() != 0 || !strings.Contains(buf.String(), tt.want) {
				t.Errorf("log = %q, want %q", buf.String(), tt.want)
			}
		})
	}
}

func TestQueryLoggerStartStoresTime(t *testing.T) {
	ctx := NewQueryLogger(slog.Default(), 0).TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{})
	if _, ok := ctx.Value(startKey{}).(time.Time); !ok {
		t.Fatal("start time not stored in context")
	}
}

func TestNilLoggerDoesNotPanic(t *testing.T) {
	NewQueryLogger(nil, 0).end(context.Background(), time.Now(), "SELECT 1", errors.New("boom"))

	c := config{logger: slog.Default()}
	WithLogger(nil)(&c)
	if c.logger == nil {
		t.Fatal("WithLogger(nil) cleared the logger")
	}
}
