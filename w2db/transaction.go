package w2db

import (
	"context"
	"database/sql"
)

// WithinTransaction runs fn inside a database transaction.
//
// The transaction is committed when fn returns nil. If fn returns an error, or
// commit fails, the deferred rollback leaves the transaction closed.
func WithinTransaction(db *sql.DB, fn func(tx *sql.Tx) error) error {
	return WithinTransactionContext(context.Background(), db,
		func(_ context.Context, tx *sql.Tx) error {
			return fn(tx)
		},
	)
}

// WithinTransactionContext runs fn inside a database transaction created with ctx.
//
// The same context is passed to fn so nested calls can use it for query cancellation and logging.
func WithinTransactionContext(ctx context.Context, db *sql.DB, fn func(ctx context.Context, tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := fn(ctx, tx); err != nil {
		return err
	}

	return tx.Commit()
}

// withTx runs fn inside a new transaction when db can begin one (*sql.DB or *sql.Conn),
// and directly on db otherwise, for example when db is already a *sql.Tx.
// SQLite does not support nested transactions, so an existing *sql.Tx is reused.
func withTx(ctx context.Context, db QueryExecer, fn func(tx QueryExecer) (int, error)) (int, error) {
	beginner, ok := db.(interface {
		BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
	})
	if !ok {
		return fn(db)
	}

	tx, err := beginner.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	affected, err := fn(tx)
	if err != nil {
		return 0, err
	}

	return affected, tx.Commit()
}
