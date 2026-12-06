# db

`db` provides PostgreSQL pool setup, error classification, query logging, and a
test helper for [pgx v5](https://github.com/jackc/pgx) applications that own their
SQL and migrations.

Use a dedicated tool if you need an ORM, a production migration runner, or
support for another database. For pagination, see
[page](https://github.com/rum-go-framework/page).

## Install

Install `db` and, optionally, the integration test helper.

```sh
go get github.com/rum-go-framework/db

# Optional integration test helper
go get github.com/rum-go-framework/db/dbtest
```

## Quick start

Set `DATABASE_URL` to a PostgreSQL connection string for a database with a
`users` table containing `id` and `email` columns.

The example opens a pool and looks up a user's email.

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
		db.WithTracer(db.NewQueryLogger(
			slog.Default(), 200*time.Millisecond,
		)),
	)
	if err != nil {
		return err
	}
	defer pool.Close()

	var email string
	err = db.Classify(pool.QueryRow(
		ctx, "SELECT email FROM users WHERE id = $1", 42,
	).Scan(&email))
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

### Open

`db.Open` parses the DSN, creates a pool, and pings PostgreSQL with `ctx`.

```go
func Open(
	ctx context.Context, dsn string, opts ...Option,
) (*pgxpool.Pool, error)
```

It returns wrapped errors from DSN parsing, pool creation, or ping, and closes
the pool if the ping fails. On success, it logs the host, database, and
connection limit at info level.

### WithMaxConns

`db.WithMaxConns` overrides the parsed connection limit when `n` is positive.

```go
func WithMaxConns(n int32) Option
```

A non-positive value keeps `pool_max_conns` from the DSN if set, or the pgx
default (the greater of 4 and `runtime.NumCPU()`).

### WithLogger

`db.WithLogger` sets the startup logger.

```go
func WithLogger(l *slog.Logger) Option
```

The logger defaults to `slog.Default()`. A nil logger is ignored, so
`WithLogger(custom)` followed by `WithLogger(nil)` keeps `custom`.

### WithTracer

`db.WithTracer` installs a query tracer.

```go
func WithTracer(t pgx.QueryTracer) Option
```

Query tracing is off by default. You can install a `*db.QueryLogger` or an
OpenTelemetry tracer.

### NewQueryLogger

`db.NewQueryLogger` takes a logger and a slow-query threshold.

```go
func NewQueryLogger(l *slog.Logger, slow time.Duration) *QueryLogger
```

A nil logger uses `slog.Default()`. The tracer logs query errors at error level
and queries that meet or exceed `slow` at warn level. A non-positive threshold
disables slow-query warnings.

A failure takes precedence over a slow-query warning. Errors matching
`pgx.ErrNoRows` are exempt from error logging but can still trigger a slow-query
warning.

## Errors

### Classify

Call `db.Classify` on errors from pgx operations, including errors from `Scan`
after `QueryRow`.

```go
func Classify(err error) error
```

Check the result with `errors.Is`.

| pgx error or PostgreSQL SQLSTATE | Sentinel |
| --- | --- |
| `pgx.ErrNoRows` | `db.ErrNotFound` |
| `23505` (unique violation) | `db.ErrConflict` |
| `23503` (foreign key violation) | `db.ErrForeignKey` |
| `23514` (check violation) | `db.ErrCheck` |
| `23502` (not-null violation) | `db.ErrNotNull` |

`Classify` returns `nil` and unmapped errors unchanged.

### ConstraintError

For constraint details, declare `var ce *db.ConstraintError` and check
`errors.As(err, &ce)`.

- `Kind` holds the sentinel.
- `Constraint` holds the reported constraint name (column name for
  `db.ErrNotNull`).
- `Err` holds the error passed to `Classify`.

The original error chain remains available, so `errors.As` can also find a
`*pgconn.PgError`. Keep raw PostgreSQL errors and constraint names inside your
application.

## Pool lifecycle

Share the pool across goroutines. The context passed to `Open` is for startup.
Pass a context to each query or transaction.

Close the pool at application shutdown. `Close` waits for checked-out
connections to return, so release acquired connections, close or consume query
rows, and finish transactions.

## Anti-patterns

### Opening a pool per request

Open the pool at startup and reuse it so requests share the same connections and
connection limit.

### Comparing errors directly to a sentinel

`Classify` wraps mapped errors, so a direct comparison to `db.ErrConflict` can
miss a match. Use `errors.Is(db.Classify(err), db.ErrConflict)`.

### Expecting Classify to detect zero affected rows

`Classify` cannot detect an `UPDATE` or `DELETE` that matched zero rows. Check
`tag.RowsAffected() == 0` after a successful `Exec` if zero matches matter.

## Integration tests

### dbtest.New

`dbtest.New` creates a pool for an isolated test schema.

```go
func New(t testing.TB, migrations fs.FS) *pgxpool.Pool
```

The helper skips the test if `TEST_DATABASE_URL` (also named by `dbtest.EnvDSN`)
is empty. Set it to a disposable PostgreSQL server using a role that can create
schemas in the database.

Each call creates a fresh schema, sets it as the pool's `search_path`, and
registers cleanup to close the pool and drop the schema. Use unqualified table
names so queries stay in the test schema.

Pass an FS rooted at your migrations directory, such as `os.DirFS("migrations")`,
or pass `nil` to skip migrations. The helper applies root-level `*.sql` files in
lexical order. Use files containing only the forward migration SQL.

The example creates the `users` table from an in-memory migration and inserts
a row.

```go
package repository_test

import (
	"testing"
	"testing/fstest"

	"github.com/rum-go-framework/db/dbtest"
)

func TestInsertUser(t *testing.T) {
	const migration = "CREATE TABLE users (email text NOT NULL UNIQUE)"
	pool := dbtest.New(t, fstest.MapFS{
		"001_users.sql": {Data: []byte(migration)},
	})
	if _, err := pool.Exec(
		t.Context(), "INSERT INTO users (email) VALUES ($1)",
		"user@example.com",
	); err != nil {
		t.Fatal(err)
	}
}
```

Run the tests against a local disposable instance.

```sh
docker run -d --rm -e POSTGRES_PASSWORD=test -p 127.0.0.1:55432:5432 postgres:17
TEST_DATABASE_URL='postgres://postgres:test@localhost:55432/postgres'\
'?sslmode=disable' go test ./...
```
