package db

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// QueryLogger is a pgx.QueryTracer that logs failed and slow queries.
type QueryLogger struct {
	logger *slog.Logger
	slow   time.Duration
}

type startKey struct{}

// NewQueryLogger logs queries that fail (except pgx.ErrNoRows, which is a
// normal outcome) at error level and queries taking at least slow at warn
// level. A non-positive slow disables slow-query logging. A nil logger means
// slog.Default.
func NewQueryLogger(l *slog.Logger, slow time.Duration) *QueryLogger {
	if l == nil {
		l = slog.Default()
	}
	return &QueryLogger{logger: l, slow: slow}
}

// TraceQueryStart implements pgx.QueryTracer.
func (q *QueryLogger) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, startKey{}, time.Now())
}

// TraceQueryEnd implements pgx.QueryTracer.
func (q *QueryLogger) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	start, _ := ctx.Value(startKey{}).(time.Time)
	q.end(ctx, start, data.CommandTag.String(), data.Err)
}

// end is split out so tests do not need a live pgx.Conn or the SQL text.
func (q *QueryLogger) end(ctx context.Context, start time.Time, tag string, err error) {
	elapsed := time.Since(start)
	switch {
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		q.logger.ErrorContext(ctx, "query failed", "command", tag, "duration", elapsed, "err", err)
	case q.slow > 0 && elapsed >= q.slow:
		q.logger.WarnContext(ctx, "slow query", "command", tag, "duration", elapsed)
	}
}
