package repository

import (
	"context"
	"database/sql"
	"errors"
)

// withTenantLock runs fn in a transaction that holds the lock of one tenant, so
// changes to the same tenant happen one at a time. It returns ErrNotFound when
// the tenant has no booking settings, and ErrBusy when waiting for the lock takes
// too long or ctx runs out of time.
func withTenantLock(ctx context.Context, db *sql.DB, tenantID string, fn func(*sql.Tx) error) error {
	err := runWithTenantLock(ctx, db, tenantID, fn)
	if err != nil && (hasSQLState(err, "55P03") || errors.Is(ctx.Err(), context.DeadlineExceeded)) {
		return ErrBusy
	}
	return err
}

func runWithTenantLock(ctx context.Context, db *sql.DB, tenantID string, fn func(*sql.Tx) error) error {
	// READ COMMITTED is required: after waiting for the lock, fn must see what
	// was committed in the meantime.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint

	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
		return err
	}
	var locked int
	err = tx.QueryRowContext(ctx,
		`SELECT 1 FROM tenant_booking_settings WHERE tenant_id = $1 FOR UPDATE`,
		tenantID,
	).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
