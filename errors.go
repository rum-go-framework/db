package db

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Sentinels returned (wrapped) by Classify.
var (
	ErrNotFound   = errors.New("db: not found")
	ErrConflict   = errors.New("db: unique violation")
	ErrForeignKey = errors.New("db: foreign key violation")
	ErrCheck      = errors.New("db: check violation")
	ErrNotNull    = errors.New("db: not null violation")
)

// ConstraintError carries a constraint failure. Kind is one of the sentinels,
// Err the error passed to Classify (possibly wrapping a *pgconn.PgError);
// errors.Is and errors.As match both.
type ConstraintError struct {
	Kind       error
	Constraint string
	Err        error
}

func (e *ConstraintError) Error() string {
	return fmt.Sprintf("%v (constraint %q): %v", e.Kind, e.Constraint, e.Err)
}

func (e *ConstraintError) Unwrap() []error { return []error{e.Kind, e.Err} }

// Classify maps pgx.ErrNoRows and constraint violations to the package
// sentinels, keeping the original error in the chain. Other errors, and nil,
// are returned unchanged.
//
// For not-null violations Constraint is the column name, as Postgres reports
// no constraint name there.
func Classify(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	var kind error
	switch pgErr.Code {
	case "23505":
		kind = ErrConflict
	case "23503":
		kind = ErrForeignKey
	case "23514":
		kind = ErrCheck
	case "23502":
		kind = ErrNotNull
	default:
		return err
	}
	name := pgErr.ConstraintName
	if kind == ErrNotNull {
		name = pgErr.ColumnName
	}
	return &ConstraintError{Kind: kind, Constraint: name, Err: err}
}
