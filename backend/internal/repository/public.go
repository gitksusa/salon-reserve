package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

var ErrNotFound = errors.New("not found")

type PublicRepository interface {
	GetPublicTenant(ctx context.Context, slug string) (*model.PublicTenant, error)
}

type postgresPublicRepository struct {
	db *sql.DB
}

func NewPublicRepository(db *sql.DB) PublicRepository {
	return &postgresPublicRepository{db: db}
}

func (r *postgresPublicRepository) GetPublicTenant(ctx context.Context, slug string) (*model.PublicTenant, error) {
	var tenantID, name string
	var phoneNumber *string
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, phone_number
		FROM tenants
		WHERE slug = $1 AND deleted_at IS NULL
	`, slug).Scan(&tenantID, &name, &phoneNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	var templateType string
	var mood *string
	err = r.db.QueryRowContext(ctx, `
		SELECT template_type, mood
		FROM tenant_site_settings
		WHERE tenant_id = $1
	`, tenantID).Scan(&templateType, &mood)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	var openTime, closeTime string
	var closedWeekdays pq.Int64Array
	err = r.db.QueryRowContext(ctx, `
		SELECT to_char(open_time, 'HH24:MI'), to_char(close_time, 'HH24:MI'), closed_weekdays
		FROM tenant_booking_settings
		WHERE tenant_id = $1
	`, tenantID).Scan(&openTime, &closeTime, &closedWeekdays)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	cwInts := make([]int, len(closedWeekdays))
	for i, v := range closedWeekdays {
		cwInts[i] = int(v)
	}

	staff, err := r.loadStaff(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	menus, err := r.loadMenus(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	return &model.PublicTenant{
		Tenant: model.PublicTenantInfo{
			Slug:        slug,
			Name:        name,
			PhoneNumber: phoneNumber,
		},
		Site: model.PublicSiteInfo{
			TemplateType: templateType,
			Mood:         mood,
		},
		Booking: model.PublicBookingInfo{
			OpenTime:       openTime,
			CloseTime:      closeTime,
			ClosedWeekdays: cwInts,
		},
		Staff: staff,
		Menus: menus,
	}, nil
}

func (r *postgresPublicRepository) loadStaff(ctx context.Context, tenantID string) ([]model.PublicStaff, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, profile
		FROM staff
		WHERE tenant_id = $1 AND is_active = true AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []model.PublicStaff{}
	for rows.Next() {
		var s model.PublicStaff
		if err := rows.Scan(&s.ID, &s.Name, &s.Profile); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *postgresPublicRepository) loadMenus(ctx context.Context, tenantID string) ([]model.PublicMenu, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, description, price, duration_minutes
		FROM menus
		WHERE tenant_id = $1 AND is_active = true AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []model.PublicMenu{}
	for rows.Next() {
		var m model.PublicMenu
		if err := rows.Scan(&m.ID, &m.Name, &m.Description, &m.Price, &m.DurationMinutes); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}
