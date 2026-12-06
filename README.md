# db

`db` provides PostgreSQL pool setup, error classification, query logging, and a test helper for [pgx v5](https://github.com/jackc/pgx) applications. Use it when your application owns its SQL and migrations. If you need an ORM, a production migration runner, or support for another database, use a dedicated tool. For pagination, see [page](https://github.com/rum-go-framework/page).

## Install

```sh
go get github.com/rum-go-framework/db
go get github.com/rum-go-framework/db/dbtest # optional integration test helper
```

## Quick start

Set `DATABASE_URL` to a PostgreSQL connection string for a database with a `users` table containing `id` and `email` columns.

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/rum-go-framework/db"
)

func main() {
	if err := run(); err != nil {
		slog.Error("look up user", "err", err)
		os.Exit(1)
	}
}

func run() error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.Open(ctx, dsn,
		db.WithMaxConns(20),
		db.WithTracer(db.NewQueryLogger(slog.Default(), 200*time.Millisecond)),
	)
	if err != nil {
		return err
	}
	defer pool.Close()

	var email string
	err = db.Classify(pool.QueryRow(ctx, "SELECT email FROM users WHERE id = $1", 42).Scan(&email))
	switch {
	case errors.Is(err, db.ErrNotFound):
		fmt.Println("User 42 was not found")
	case err != nil:
		return err
	default:
		fmt.Println(email)
	}
	return nil
}
```

## Pool and logging

`db.Open(ctx context.Context, dsn string, opts ...db.Option) (*pgxpool.Pool, error)` parses the DSN, creates a pool, and pings PostgreSQL with `ctx`. It returns wrapped errors from DSN parsing, pool creation, or ping, and closes the pool if the ping fails. On success it logs the host, database, and connection limit at info level.

| Option | Behavior |
| --- | --- |
| `db.WithMaxConns(n int32)` | A positive value overrides the parsed limit. A non-positive value keeps `pool_max_conns` from the DSN if set, or the pgx default (the greater of 4 and `runtime.NumCPU()`). |
| `db.WithLogger(l *slog.Logger)` | Sets the startup logger. Defaults to `slog.Default()`. A nil logger is ignored, so `WithLogger(custom)` followed by `WithLogger(nil)` keeps `custom`. |
| `db.WithTracer(t pgx.QueryTracer)` | Installs a query tracer, such as `*db.QueryLogger` or an OpenTelemetry tracer. Query tracing is off by default. |

`db.NewQueryLogger(l *slog.Logger, slow time.Duration) *db.QueryLogger` takes a logger (nil means `slog.Default()`). It logs query errors at error level and queries that meet or exceed `slow` at warn level. A failure takes precedence over a slow-query warning. Errors matching `pgx.ErrNoRows` are exempt from error logging but can still trigger a slow-query warning. A non-positive threshold disables slow-query warnings.

Share the pool across goroutines. The context passed to `Open` is for startup. Pass a context to each query or transaction. Close the pool at application shutdown. `Close` waits for checked-out connections to return, so release acquired connections, close or consume query rows, and finish transactions.

## Errors

Call `db.Classify(err error) error` on errors from pgx operations, including `QueryRow(...).Scan(...)`. Check the result with `errors.Is`.

| pgx error or PostgreSQL SQLSTATE | Sentinel |
| --- | --- |
| `pgx.ErrNoRows` | `db.ErrNotFound` |
| `23505` (unique violation) | `db.ErrConflict` |
| `23503` (foreign key violation) | `db.ErrForeignKey` |
| `23514` (check violation) | `db.ErrCheck` |
| `23502` (not-null violation) | `db.ErrNotNull` |

`Classify` returns `nil` and unmapped errors unchanged. For constraint details, declare `var ce *db.ConstraintError` and check `errors.As(err, &ce)`. Its `Kind` holds the sentinel, `Constraint` holds the reported constraint name (column name for `db.ErrNotNull`), and `Err` holds the error passed to `Classify`. The original error chain remains available, so `errors.As` can also find a `*pgconn.PgError`. Keep raw PostgreSQL errors and constraint names inside your application.

## Anti-patterns

- Avoid opening a pool per request. Open it at startup and reuse it so requests share the same connections and connection limit.
- Avoid comparing `err == db.ErrConflict`. Use `errors.Is(db.Classify(err), db.ErrConflict)` because `Classify` wraps mapped errors.
- Avoid expecting `Classify` to detect an `UPDATE` or `DELETE` that matched zero rows. Check `tag.RowsAffected() == 0` after a successful `Exec` if zero matches matter.

## Integration tests

`dbtest.New(t testing.TB, migrations fs.FS) *pgxpool.Pool` skips the test if `TEST_DATABASE_URL` (also named by `dbtest.EnvDSN`) is empty. Set it to a disposable PostgreSQL server using a role that can create schemas in the database. Each call creates a fresh schema, sets it as the pool's `search_path`, and registers cleanup to close the pool and drop the schema. Use unqualified table names so queries stay in the test schema.

Pass an FS rooted at your migrations directory, such as `os.DirFS("migrations")`, or pass `nil` to skip migrations. The helper applies root-level `*.sql` files in lexical order. Use files containing only the forward migration SQL.

```go
package repository_test

import (
	"testing"
	"testing/fstest"

	"github.com/rum-go-framework/db/dbtest"
)

func TestInsertUser(t *testing.T) {
	pool := dbtest.New(t, fstest.MapFS{
		"001_users.sql": {Data: []byte("CREATE TABLE users (email text NOT NULL UNIQUE)")},
	})
	if _, err := pool.Exec(t.Context(), "INSERT INTO users (email) VALUES ($1)", "user@example.com"); err != nil {
		t.Fatal(err)
	}
}
```

To run tests against a local disposable instance:

```sh
docker run -d --rm -e POSTGRES_PASSWORD=test -p 127.0.0.1:55432:5432 postgres:17
TEST_DATABASE_URL='postgres://postgres:test@localhost:55432/postgres?sslmode=disable' go test ./...
```
