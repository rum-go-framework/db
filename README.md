# db

Postgres plumbing for [pgx v5](https://github.com/jackc/pgx) apps: pool setup, typed errors, a query logger, pagination and a test helper. Schema, queries and migrations stay in your app.

```go
pool, err := db.Open(ctx, os.Getenv("DATABASE_URL"),
	db.WithMaxConns(20),
	db.WithTracer(db.NewQueryLogger(logger, 200*time.Millisecond))) // logs errors and slow queries via slog
defer pool.Close()
```

OpenTelemetry is not included: plug `otelpgx` (or any `pgx.QueryTracer`) in with `db.WithTracer`.

## Errors

```go
err := db.Classify(q.CreateUser(ctx, arg))
switch {
case errors.Is(err, db.ErrConflict): // 23505
case errors.Is(err, db.ErrNotFound): // pgx.ErrNoRows
}
var ce *db.ConstraintError // Kind, Constraint (column name for ErrNotNull), Err
if errors.As(err, &ce) { ... }
```

`ErrForeignKey` (23503), `ErrCheck` (23514) and `ErrNotNull` (23502) work the same. The original `*pgconn.PgError` stays in the chain. Keep the result inside your repository layer: raw constraint names should not reach API clients.

## Pagination

`db.NewPage(offset, limit)` clamps client input (offset >= 0, limit in 1..100, default 50). `db.PageInfo{Page, Total}` offers `HasNext` and `HasPrev`.

## Tests

```go
pool := dbtest.New(t, os.DirFS("../migrations")) // *.sql applied in lexical order
```

Needs `TEST_DATABASE_URL` pointing at a disposable server (the test is skipped otherwise), e.g. `docker run -d --rm -e POSTGRES_PASSWORD=test -p 55432:5432 postgres:17` and `TEST_DATABASE_URL=postgres://postgres:test@localhost:55432/postgres`. Each test gets its own schema, dropped on cleanup; do not schema-qualify table names. Migration files must contain only the "up" SQL.
