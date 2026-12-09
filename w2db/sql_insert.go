package w2db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/huandu/go-sqlbuilder"
)

// InsertOptions configures Insert and InsertContext.
type InsertOptions struct {
	// Into is the trusted table name or insert target.
	Into string

	// Values lists values keyed by trusted column names.
	//
	// Values that implement Providable are skipped when IsProvided returns false.
	Values map[string]any

	// Returning is the trusted ID column read back with INSERT ... RETURNING.
	//
	// Set it for drivers without LastInsertId, such as PostgreSQL. MySQL has no
	// RETURNING, so Insert returns an error there without writing anything.
	Returning string

	// Flavor overrides the package default SQL dialect when non-zero.
	Flavor sqlbuilder.Flavor

	// Logger overrides the package default SQL logger when non-nil.
	Logger *slog.Logger
}

// Insert inserts one row using context.Background and returns its ID.
// The ID is LastInsertId, or the Returning column when it is set.
func Insert(db QueryExecer, opts InsertOptions) (int, error) {
	return InsertContext(context.Background(), db, opts)
}

// InsertContext inserts one row and returns its ID.
// The ID is LastInsertId, or the Returning column when it is set.
func InsertContext(ctx context.Context, db QueryExecer, opts InsertOptions) (int, error) {
	if opts.Into == "" {
		return 0, errors.New("opts.Into is required")
	}

	flavor := flavorOr(opts.Flavor)
	logger := loggerOr(opts.Logger)

	// go-sqlbuilder drops RETURNING for MySQL, so the row would be saved and reading the ID would fail
	if opts.Returning != "" && flavor == sqlbuilder.MySQL {
		return 0, errors.New("opts.Returning is not supported by MySQL")
	}

	cols := make([]string, 0, len(opts.Values))
	values := make([]any, 0, len(opts.Values))
	for k, v := range opts.Values {
		if p, ok := v.(Providable); ok && !p.IsProvided() {
			continue
		}
		cols = append(cols, k)
		values = append(values, v)
	}

	if len(cols) == 0 {
		return 0, errors.New("opts.Values has no provided values")
	}

	builder := sqlbuilder.InsertInto(opts.Into)
	builder.Cols(cols...)
	builder.Values(values...)

	if opts.Returning != "" {
		builder.Returning(opts.Returning)
		query, args := builder.BuildWithFlavor(flavor)

		var id int
		begin := time.Now()
		err := db.QueryRowContext(ctx, query, args...).Scan(&id)
		traceSQL(ctx, logger, begin, query, args, err)
		if err != nil {
			return 0, fmt.Errorf("insert: %w", err)
		}
		return id, nil
	}

	query, args := builder.BuildWithFlavor(flavor)

	begin := time.Now()
	result, err := db.ExecContext(ctx, query, args...)
	traceSQL(ctx, logger, begin, query, args, err)
	if err != nil {
		return 0, fmt.Errorf("insert: %w", err)
	}

	lastInsertID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("last insert id: %w", err)
	}

	return int(lastInsertID), nil
}
