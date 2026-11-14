package db

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestClassify(t *testing.T) {
	pg := func(code string) *pgconn.PgError {
		return &pgconn.PgError{Code: code, ConstraintName: "c_name", ColumnName: "col"}
	}
	tests := []struct {
		name       string
		err        error
		want       error
		constraint string
	}{
		{"no rows", pgx.ErrNoRows, ErrNotFound, ""},
		{"unique", pg("23505"), ErrConflict, "c_name"},
		{"fk", pg("23503"), ErrForeignKey, "c_name"},
		{"check", pg("23514"), ErrCheck, "c_name"},
		{"not null uses column", pg("23502"), ErrNotNull, "col"},
		{"wrapped pg error", fmt.Errorf("insert: %w", pg("23505")), ErrConflict, "c_name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.err)
			if !errors.Is(got, tt.want) {
				t.Fatalf("Classify() = %v, want Is %v", got, tt.want)
			}
			if !errors.Is(got, tt.err) {
				t.Errorf("original error lost from chain")
			}
			var pgErr *pgconn.PgError
			if tt.err != pgx.ErrNoRows && !errors.As(got, &pgErr) {
				t.Errorf("*pgconn.PgError not reachable")
			}
			var ce *ConstraintError
			if errors.As(got, &ce) && ce.Constraint != tt.constraint {
				t.Errorf("Constraint = %q, want %q", ce.Constraint, tt.constraint)
			}
		})
	}
}

func TestClassifyPassthrough(t *testing.T) {
	if Classify(nil) != nil {
		t.Error("nil must stay nil")
	}
	other := errors.New("boom")
	if Classify(other) != other {
		t.Error("unrelated error must be returned unchanged")
	}
	pgOther := &pgconn.PgError{Code: "42P01"}
	if Classify(pgOther) != error(pgOther) {
		t.Error("unmapped pg code must be returned unchanged")
	}
}
