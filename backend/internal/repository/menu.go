package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

const maxMenusPerTenant = 100

var adminMenuCols = `id, name, description, price, duration_minutes, is_active, ` + updatedAtSQL("menus")

func scanAdminMenu(row interface{ Scan(dest ...any) error }) (model.AdminMenu, error) {
	var m model.AdminMenu
	err := row.Scan(&m.ID, &m.Name, &m.Description, &m.Price, &m.DurationMinutes, &m.IsActive, &m.UpdatedAt)
	return m, err
}

type MenuRepository interface {
	ListMenus(ctx context.Context, tenantID string) ([]model.AdminMenu, error)
	CreateMenu(ctx context.Context, tenantID string, input model.MenuInput) (model.AdminMenu, error)
	UpdateMenu(ctx context.Context, tenantID, menuID string, input model.MenuInput) (model.AdminMenu, error)
}

type postgresMenuRepository struct {
	db *sql.DB
}

func NewMenuRepository(db *sql.DB) MenuRepository {
	return &postgresMenuRepository{db: db}
}

func (r *postgresMenuRepository) ListMenus(ctx context.Context, tenantID string) ([]model.AdminMenu, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+adminMenuCols+`
		FROM menus
		WHERE tenant_id = $1 AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []model.AdminMenu{}
	for rows.Next() {
		m, err := scanAdminMenu(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (r *postgresMenuRepository) CreateMenu(ctx context.Context, tenantID string, input model.MenuInput) (model.AdminMenu, error) {
	var menu model.AdminMenu
	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM menus WHERE tenant_id = $1 AND deleted_at IS NULL`,
			tenantID,
		).Scan(&count); err != nil {
			return err
		}
		if count >= maxMenusPerTenant {
			return ErrTooManyMenus
		}

		var err error
		menu, err = scanAdminMenu(tx.QueryRowContext(ctx, `
			INSERT INTO menus (tenant_id, name, description, price, duration_minutes, is_active)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING `+adminMenuCols,
			tenantID, input.Name, input.Description, input.Price, input.DurationMinutes, input.IsActive))
		return err
	})
	if err != nil {
		return model.AdminMenu{}, err
	}
	return menu, nil
}

func (r *postgresMenuRepository) UpdateMenu(ctx context.Context, tenantID, menuID string, input model.MenuInput) (model.AdminMenu, error) {
	var menu model.AdminMenu
	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		var updatedAt string
		err := tx.QueryRowContext(ctx, `
			SELECT `+updatedAtSQL("menus")+`
			FROM menus
			WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL
		`, tenantID, menuID).Scan(&updatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if updatedAt != input.UpdatedAt {
			return ErrVersionConflict
		}

		menu, err = scanAdminMenu(tx.QueryRowContext(ctx, `
			UPDATE menus
			SET name = $3, description = $4, price = $5, duration_minutes = $6, is_active = $7, updated_at = clock_timestamp()
			WHERE tenant_id = $1 AND id = $2
			RETURNING `+adminMenuCols,
			tenantID, menuID, input.Name, input.Description, input.Price, input.DurationMinutes, input.IsActive))
		return err
	})
	if err != nil {
		return model.AdminMenu{}, err
	}
	return menu, nil
}
