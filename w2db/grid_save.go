package w2db

import (
	"context"
	"errors"
	"fmt"

	"github.com/dv1x3r/w2go/w2"
)

// SaveGridOptions configures SaveGrid and SaveGridContext.
type SaveGridOptions[T any] struct {
	// BuildOptions converts one changed grid record into UpdateOptions.
	BuildOptions func(change T) UpdateOptions
}

// SaveGrid saves all changed grid rows using context.Background.
func SaveGrid[T any](db QueryExecer, req w2.SaveGridRequest[T], opts SaveGridOptions[T]) (int, error) {
	return SaveGridContext(context.Background(), db, req, opts)
}

// SaveGridContext saves all changed grid rows and returns the total affected
// row count.
//
// When db is a *sql.DB or *sql.Conn, SaveGridContext opens a transaction around
// all row updates. When db is already a *sql.Tx, it uses that transaction directly.
func SaveGridContext[T any](ctx context.Context, db QueryExecer, req w2.SaveGridRequest[T], opts SaveGridOptions[T]) (int, error) {
	return withTx(ctx, db, func(tx QueryExecer) (int, error) {
		return saveGridContext(ctx, tx, req, opts)
	})
}

func saveGridContext[T any](ctx context.Context, db QueryExecer, req w2.SaveGridRequest[T], opts SaveGridOptions[T]) (int, error) {
	if opts.BuildOptions == nil {
		return 0, errors.New("opts.BuildOptions is required")
	}

	if len(req.Changes) == 0 {
		return 0, nil
	}

	var affected int

	for i, change := range req.Changes {
		n, err := UpdateContext(ctx, db, opts.BuildOptions(change))
		if err != nil {
			return 0, fmt.Errorf("update [%d]: %w", i, err)
		}
		affected += n
	}

	return affected, nil
}
