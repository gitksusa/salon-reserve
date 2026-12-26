package repository

import (
	"context"
	"database/sql"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

type UserRepository interface {
	// FindUserByEmail returns a non-deleted user regardless of enabled status.
	// Used during login so the caller can do a constant-time hash compare first.
	FindUserByEmail(ctx context.Context, email string) (*model.User, error)
	// GetEnabledUserByID returns the user only when enabled and not deleted.
	// Used by auth middleware on every authenticated request.
	GetEnabledUserByID(ctx context.Context, id string) (*model.User, error)
}

type postgresUserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) UserRepository {
	return &postgresUserRepository{db: db}
}

func (r *postgresUserRepository) FindUserByEmail(ctx context.Context, email string) (*model.User, error) {
	u := &model.User{}
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, email, password, enabled
		FROM users
		WHERE lower(email) = lower($1) AND deleted_at IS NULL
	`, email).Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.Enabled)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (r *postgresUserRepository) GetEnabledUserByID(ctx context.Context, id string) (*model.User, error) {
	u := &model.User{}
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, email
		FROM users
		WHERE id = $1 AND enabled = true AND deleted_at IS NULL
	`, id).Scan(&u.ID, &u.Name, &u.Email)
	if err != nil {
		return nil, err
	}
	u.Enabled = true
	return u, nil
}
