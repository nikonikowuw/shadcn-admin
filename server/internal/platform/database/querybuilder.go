package database

import (
	"strings"

	"github.com/jackc/pgx/v5"
)

const (
	// DefaultPageSize is the standard page size when omitted by clients.
	DefaultPageSize = 20
	// MaxPageSize caps list queries to prevent unbounded scans and memory spikes.
	MaxPageSize = 100
)

// WhereBuilder assembles parameterized PostgreSQL WHERE predicates using pgx.NamedArgs.
type WhereBuilder struct {
	clauses []string
	args    pgx.NamedArgs
}

// NewWhereBuilder creates an empty dynamic predicate builder.
func NewWhereBuilder() *WhereBuilder {
	return &WhereBuilder{
		args: make(pgx.NamedArgs),
	}
}

// And appends a SQL predicate clause and optional named parameter value.
func (b *WhereBuilder) And(clause, name string, val any) *WhereBuilder {
	b.clauses = append(b.clauses, clause)
	if name != "" {
		b.args[name] = val
	}
	return b
}

// SetArg binds an additional named parameter without adding a predicate clause.
func (b *WhereBuilder) SetArg(name string, val any) *WhereBuilder {
	if name != "" {
		b.args[name] = val
	}
	return b
}

// SQL returns "WHERE <c1> AND <c2> ..." or an empty string when no clauses were added.
func (b *WhereBuilder) SQL() string {
	if len(b.clauses) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(b.clauses, " AND ")
}

// Args returns the pgx.NamedArgs map for query execution.
func (b *WhereBuilder) Args() pgx.NamedArgs {
	return b.args
}

// ResolveOrderBy maps untrusted client sort inputs through a static allowlist to prevent SQL injection.
func ResolveOrderBy(sortBy, sortDir string, allowlist map[string]string, defaultExpr string) string {
	col, ok := allowlist[strings.ToLower(strings.TrimSpace(sortBy))]
	if !ok || col == "" {
		return defaultExpr
	}

	dir := "DESC"
	if strings.EqualFold(strings.TrimSpace(sortDir), "asc") {
		dir = "ASC"
	}
	return col + " " + dir
}

// NormalizePagination enforces positive page numbers and bounds pageSize within [1, MaxPageSize].
func NormalizePagination(page, pageSize int) (normPage, normSize, offset int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return page, pageSize, (page - 1) * pageSize
}

var likeEscaper = strings.NewReplacer(
	`\`, `\\`,
	`%`, `\%`,
	`_`, `\_`,
)

// EscapeLikePattern escapes LIKE/ILIKE metacharacters so user keywords match literally under ESCAPE '\'.
func EscapeLikePattern(keyword string) string {
	return likeEscaper.Replace(keyword)
}
