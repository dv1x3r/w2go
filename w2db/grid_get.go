package w2db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/dv1x3r/w2go/w2"
	"github.com/dv1x3r/w2go/w2sql"
	"github.com/huandu/go-sqlbuilder"
)

// GetGridBuildOptions is passed to GetGridOptions.Build.
type GetGridBuildOptions struct {
	// Request is the grid request being answered, for filters that depend on it.
	Request w2.GetGridRequest

	// Counting is true while Build shapes the total row count query, and false for the page of rows.
	Counting bool
}

// GetGridOptions configures GetGrid and GetGridContext.
type GetGridOptions[T any] struct {
	// From is the table, view, or join expression used in the FROM clause.
	From string

	// Select lists the SQL expressions returned for each grid row.
	// Column names must be unique (alias duplicates with AS, e.g. "s.name AS status_name"),
	// because the total is counted from a subquery and MySQL rejects duplicate names there.
	Select []string

	// Where maps w2grid search field names to trusted SQL expressions.
	Where map[string]string

	// OrderBy maps w2grid sort field names to trusted SQL expressions.
	OrderBy map[string]string

	// Build customizes the SELECT query, for example by adding joins or fixed filters.
	// It runs twice: for the total row count (Counting true) and for the page of rows.
	// Add ORDER BY only when Counting is false, so the count does not sort every row.
	Build func(sb *sqlbuilder.SelectBuilder, opts GetGridBuildOptions)

	// Scan copies the current data row into record.
	Scan func(rows *sql.Rows, record *T) error

	// Flavor overrides the package default SQL dialect when non-zero.
	Flavor sqlbuilder.Flavor

	// Logger overrides the package default SQL logger when non-nil.
	Logger *slog.Logger
}

// GetGrid loads records for a w2grid request using context.Background.
func GetGrid[T any](db QueryExecer, req w2.GetGridRequest, opts GetGridOptions[T]) (w2.GetGridResponse[T], error) {
	return GetGridContext(context.Background(), db, req, opts)
}

// GetGridContext loads a filtered, sorted, and paginated w2grid response.
//
// It runs one count query for the filtered total and one data query for the
// current page. Search and sort fields are ignored unless they exist in the
// corresponding mapping.
func GetGridContext[T any](ctx context.Context, db QueryExecer, req w2.GetGridRequest, opts GetGridOptions[T]) (w2.GetGridResponse[T], error) {
	if opts.From == "" {
		return w2.GetGridResponse[T]{}, errors.New("opts.From is required")
	}

	if len(opts.Select) == 0 {
		return w2.GetGridResponse[T]{}, errors.New("opts.Select is required")
	}

	if opts.Scan == nil {
		return w2.GetGridResponse[T]{}, errors.New("opts.Scan is required")
	}

	flavor := flavorOr(opts.Flavor)
	logger := loggerOr(opts.Logger)

	var total int
	var records []T

	// count the rows of the filtered query, so GROUP BY or DISTINCT added by Build keep the total right
	countSub := sqlbuilder.Select(opts.Select...).From(opts.From)
	countSub.SetFlavor(flavor)
	if opts.Build != nil {
		opts.Build(countSub, GetGridBuildOptions{Request: req, Counting: true})
	}

	w2sql.Where(countSub, req, opts.Where)
	countBuilder := sqlbuilder.Select("count(*)")
	countBuilder.From(countBuilder.BuilderAs(countSub, "t"))
	query, args := countBuilder.BuildWithFlavor(flavor)

	begin := time.Now()
	err := db.QueryRowContext(ctx, query, args...).Scan(&total)
	traceSQL(ctx, logger, begin, query, args, err)
	if err != nil {
		return w2.GetGridResponse[T]{}, err
	}

	dataBuilder := sqlbuilder.Select(opts.Select...).From(opts.From)
	dataBuilder.SetFlavor(flavor)
	if opts.Build != nil {
		opts.Build(dataBuilder, GetGridBuildOptions{Request: req})
	}

	w2sql.Where(dataBuilder, req, opts.Where)
	w2sql.OrderBy(dataBuilder, req, opts.OrderBy)
	w2sql.Limit(dataBuilder, req)
	w2sql.Offset(dataBuilder, req)
	query, args = dataBuilder.Build()

	begin = time.Now()
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		traceSQL(ctx, logger, begin, query, args, err)
		return w2.GetGridResponse[T]{}, err
	}
	defer rows.Close()

	capacity := total
	if req.Limit > 0 {
		capacity = min(total, req.Limit)
	}
	records = make([]T, 0, capacity)

	for rows.Next() {
		var record T
		if err := opts.Scan(rows, &record); err != nil {
			traceSQL(ctx, logger, begin, query, args, err)
			return w2.GetGridResponse[T]{}, fmt.Errorf("scan: %w", err)
		}
		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		traceSQL(ctx, logger, begin, query, args, err)
		return w2.GetGridResponse[T]{}, err
	}

	traceSQL(ctx, logger, begin, query, args, nil)
	return w2.NewGetGridResponse(records, total), nil
}
