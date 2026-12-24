package database

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tianshu/server/internal/platform/apperr"
)

// PostgreSQL SQLSTATE codes translated into domain-safe application errors.
const (
	pgCodeUniqueViolation     = "23505"
	pgCodeForeignKeyViolation = "23503"
	pgCodeRestrictViolation   = "23001"
	pgCodeCheckViolation      = "23514"
	pgCodeInvalidTextRep      = "22P02"
)

// MapError translates pgx and PostgreSQL driver errors into safe AppError values
// without exposing SQL statements, table names, or constraint internals.
func MapError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound(apperr.CodeNotFound, "requested resource was not found").WithCause(err)
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgCodeUniqueViolation:
			return apperr.Conflict(apperr.CodeConflict, "resource already exists").WithCause(err)
		case pgCodeForeignKeyViolation, pgCodeRestrictViolation:
			return apperr.Conflict(apperr.CodeConflict, "referenced resource constraint violation").WithCause(err)
		case pgCodeCheckViolation:
			return apperr.ValidationFailed(nil).WithCause(err)
		case pgCodeInvalidTextRep:
			return apperr.BadRequest(apperr.CodeBadRequest, "invalid identifier or input syntax").WithCause(err)
		}
	}

	return apperr.Internal(err)
}
