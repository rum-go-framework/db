// Package db opens pgx v5 pools and maps Postgres errors to typed sentinels.
package db

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type config struct {
	maxConns int32
	tracer   pgx.QueryTracer
	logger   *slog.Logger
}

// Option customizes Open.
type Option func(*config)

// WithMaxConns caps the pool size; non-positive values keep the pgx default.
func WithMaxConns(n int32) Option { return func(c *config) { c.maxConns = n } }

// WithTracer sets the query tracer, e.g. NewQueryLogger or an otelpgx tracer.
func WithTracer(t pgx.QueryTracer) Option { return func(c *config) { c.tracer = t } }

// WithLogger sets the logger used by Open itself. It defaults to slog.Default.
// A nil logger is ignored.
func WithLogger(l *slog.Logger) Option {
	return func(c *config) {
		if l != nil {
			c.logger = l
		}
	}
}

// Open parses dsn, builds a pool and pings it so misconfiguration fails at
// startup rather than on the first query. The caller owns Close.
func Open(ctx context.Context, dsn string, opts ...Option) (*pgxpool.Pool, error) {
	c := config{logger: slog.Default()}
	for _, o := range opts {
		o(&c)
	}

	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("db: parse dsn: %w", err)
	}
	if c.maxConns > 0 {
		pc.MaxConns = c.maxConns
	}
	if c.tracer != nil {
		pc.ConnConfig.Tracer = c.tracer
	}

	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	// Host and database only: the DSN carries the password.
	c.logger.Info("database connected", "host", pc.ConnConfig.Host, "database", pc.ConnConfig.Database, "max_conns", pc.MaxConns)
	return pool, nil
}
