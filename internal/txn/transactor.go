// Package txn provides a small helper to run database work in a single
// transaction (BEGIN / COMMIT / ROLLBACK) so services don't repeat the
// boilerplate. Repositories join a transaction via their WithTx(tx) method,
// which rebinds their sqlc Queries to the transaction.
package txn

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Transactor struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

// RunInTx runs fn inside one transaction: BEGIN, then COMMIT if fn returns nil,
// or ROLLBACK if fn returns an error (or panics). Every repo operation run on the
// tx handed to fn commits or rolls back together — all-or-nothing.
func (t *Transactor) RunInTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := t.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op once committed

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
