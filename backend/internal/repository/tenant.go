package repository

import (
	"context"
	"database/sql"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

type TenantRepository interface {
	// GetTenantForMember returns the tenant only when the user is an active owner member.
	// Returns sql.ErrNoRows for non-existent tenants, deleted tenants, non-members,
	// deleted memberships, soft-deleted tenant rows, and staff role.
	GetTenantForMember(ctx context.Context, slug, userID string) (*model.Tenant, error)
	// ListUserTenants returns all tenants the user actively owns.
	ListUserTenants(ctx context.Context, userID string) ([]model.TenantMembership, error)
}

type postgresTenantRepository struct {
	db *sql.DB
}

func NewTenantRepository(db *sql.DB) TenantRepository {
	return &postgresTenantRepository{db: db}
}

func (r *postgresTenantRepository) GetTenantForMember(ctx context.Context, slug, userID string) (*model.Tenant, error) {
	t := &model.Tenant{}
	err := r.db.QueryRowContext(ctx, `
		SELECT t.id, t.slug, t.name
		FROM tenants t
		JOIN tenant_users tu ON tu.tenant_id = t.id
		WHERE t.slug = $1
		  AND tu.user_id = $2
		  AND tu.role = 'owner'
		  AND tu.deleted_at IS NULL
		  AND t.deleted_at IS NULL
	`, slug, userID).Scan(&t.ID, &t.Slug, &t.Name)
	if err != nil {
		return nil, err
	}
	return t, nil
}

func (r *postgresTenantRepository) ListUserTenants(ctx context.Context, userID string) ([]model.TenantMembership, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT t.id, t.slug, t.name, tu.role
		FROM tenants t
		JOIN tenant_users tu ON tu.tenant_id = t.id
		WHERE tu.user_id = $1
		  AND tu.role = 'owner'
		  AND tu.deleted_at IS NULL
		  AND t.deleted_at IS NULL
		ORDER BY tu.created_at
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var memberships []model.TenantMembership
	for rows.Next() {
		var m model.TenantMembership
		if err := rows.Scan(&m.ID, &m.Slug, &m.Name, &m.Role); err != nil {
			return nil, err
		}
		memberships = append(memberships, m)
	}
	return memberships, rows.Err()
}
