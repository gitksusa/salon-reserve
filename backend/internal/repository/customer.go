package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

type CustomerRepository interface {
	SearchCustomers(ctx context.Context, tenantID string, search model.CustomerSearch) ([]model.CustomerSummary, bool, error)
	GetCustomer(ctx context.Context, tenantID, customerID string, now time.Time) (model.CustomerDetail, error)
}

type postgresCustomerRepository struct {
	db *sql.DB
}

func NewCustomerRepository(db *sql.DB) CustomerRepository {
	return &postgresCustomerRepository{db: db}
}

const customersPerPage = 50

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// containsPattern returns a LIKE pattern in which %, _ and \ are plain characters.
func containsPattern(s string) string {
	return "%" + likeEscaper.Replace(s) + "%"
}

// SearchCustomers returns one page of customers and whether there are more.
func (r *postgresCustomerRepository) SearchCustomers(ctx context.Context, tenantID string, search model.CustomerSearch) ([]model.CustomerSummary, bool, error) {
	args := []any{tenantID, customersPerPage + 1, (search.Page - 1) * customersPerPage}
	where := ""
	switch {
	case search.Phone != "" && search.ExactPhone:
		where = `AND c.phone_number = $4`
		args = append(args, search.Phone)
	case search.Phone != "":
		where = `AND c.phone_number LIKE $4`
		args = append(args, containsPattern(search.Phone))
	case search.NameKana != "":
		// Spaces are ignored, including the full-width one
		where = `AND (translate(c.name_kana, ' 　', '') LIKE $4 OR translate(c.name, ' 　', '') LIKE $5)`
		args = append(args, containsPattern(search.NameKana), containsPattern(search.Name))
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.name_kana, c.name, c.phone_number,
			to_char(max(tr.visited_on), 'YYYY-MM-DD'), count(tr.id)
		FROM customers c
		LEFT JOIN treatment_records tr ON tr.tenant_id = c.tenant_id AND tr.customer_id = c.id AND tr.deleted_at IS NULL
		WHERE c.tenant_id = $1 AND c.deleted_at IS NULL `+where+`
		GROUP BY c.id
		ORDER BY c.name_kana, c.id
		LIMIT $2 OFFSET $3`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	list := []model.CustomerSummary{}
	for rows.Next() {
		var c model.CustomerSummary
		if err := rows.Scan(&c.ID, &c.NameKana, &c.Name, &c.Phone, &c.LastVisitedOn, &c.VisitCount); err != nil {
			return nil, false, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	if len(list) > customersPerPage {
		return list[:customersPerPage], true, nil
	}
	return list, false, nil
}

func (r *postgresCustomerRepository) GetCustomer(ctx context.Context, tenantID, customerID string, now time.Time) (model.CustomerDetail, error) {
	// All parts are read from one snapshot: otherwise a record that is saved in the
	// meantime could be shown with its old total and its new items.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return model.CustomerDetail{}, err
	}
	defer tx.Rollback() //nolint

	var detail model.CustomerDetail
	var phone *string

	err = tx.QueryRowContext(ctx, `
		SELECT id, name_kana, name, phone_number, email, counseling_note, note
		FROM customers
		WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL
	`, tenantID, customerID).Scan(
		&detail.Customer.ID, &detail.Customer.NameKana, &detail.Customer.Name,
		&phone, &detail.Customer.Email, &detail.Customer.CounselingNote, &detail.Customer.Note,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.CustomerDetail{}, ErrNotFound
	}
	if err != nil {
		return model.CustomerDetail{}, err
	}
	detail.Customer.Phone = phone

	detail.SamePhone = []model.CustomerSamePhone{}
	if phone != nil {
		spRows, err := tx.QueryContext(ctx, `
			SELECT id, name_kana
			FROM customers
			WHERE tenant_id = $1 AND phone_number = $2 AND name_kana != $3 AND deleted_at IS NULL
			ORDER BY name_kana, id
		`, tenantID, *phone, detail.Customer.NameKana)
		if err != nil {
			return model.CustomerDetail{}, err
		}
		defer spRows.Close()
		for spRows.Next() {
			var c model.CustomerSamePhone
			if err := spRows.Scan(&c.ID, &c.NameKana); err != nil {
				return model.CustomerDetail{}, err
			}
			detail.SamePhone = append(detail.SamePhone, c)
		}
		if err := spRows.Err(); err != nil {
			return model.CustomerDetail{}, err
		}
	}

	upcoming, err := queryAdminReservations(ctx, tx, tenantID,
		`AND r.kind = 'booking' AND r.status = 'confirmed' AND r.customer_id = $2 AND r.end_at > $3 ORDER BY r.start_at, r.id`,
		customerID, now)
	if err != nil {
		return model.CustomerDetail{}, err
	}
	detail.Upcoming = upcoming

	rrows, err := tx.QueryContext(ctx, `
		SELECT tr.id, to_char(tr.visited_on, 'YYYY-MM-DD'), tr.staff_id, s.name, tr.total_price,
			tr.content, tr.note, r.request_note, tr.reservation_id, `+recordUpdatedAt+`
		FROM treatment_records tr
		JOIN staff s ON s.tenant_id = tr.tenant_id AND s.id = tr.staff_id
		LEFT JOIN reservations r ON r.tenant_id = tr.tenant_id AND r.id = tr.reservation_id
		WHERE tr.tenant_id = $1 AND tr.customer_id = $2 AND tr.deleted_at IS NULL
		ORDER BY tr.visited_on DESC, tr.created_at DESC, tr.id
	`, tenantID, customerID)
	if err != nil {
		return model.CustomerDetail{}, err
	}
	defer rrows.Close()

	detail.Records = []model.TreatmentRecord{}
	recIndex := map[string]int{}
	recIDs := []string{}
	for rrows.Next() {
		var rec model.TreatmentRecord
		rec.Items = []model.TreatmentRecordItem{}
		if err := rrows.Scan(&rec.ID, &rec.VisitedOn, &rec.StaffID, &rec.StaffName, &rec.TotalPrice,
			&rec.Content, &rec.Note, &rec.RequestNote, &rec.ReservationID, &rec.UpdatedAt); err != nil {
			return model.CustomerDetail{}, err
		}
		recIndex[rec.ID] = len(detail.Records)
		recIDs = append(recIDs, rec.ID)
		detail.Records = append(detail.Records, rec)
	}
	if err := rrows.Err(); err != nil {
		return model.CustomerDetail{}, err
	}

	if len(recIDs) > 0 {
		irows, err := tx.QueryContext(ctx, `
			SELECT treatment_record_id, menu_id, menu_name, price, duration_minutes
			FROM treatment_record_items
			WHERE tenant_id = $1 AND treatment_record_id = ANY($2) AND deleted_at IS NULL
			ORDER BY created_at, id
		`, tenantID, pq.Array(recIDs))
		if err != nil {
			return model.CustomerDetail{}, err
		}
		defer irows.Close()
		for irows.Next() {
			var recID string
			var item model.TreatmentRecordItem
			if err := irows.Scan(&recID, &item.MenuID, &item.Name, &item.Price, &item.DurationMinutes); err != nil {
				return model.CustomerDetail{}, err
			}
			rec := &detail.Records[recIndex[recID]]
			rec.Items = append(rec.Items, item)
		}
		if err := irows.Err(); err != nil {
			return model.CustomerDetail{}, err
		}
	}

	stRows, err := tx.QueryContext(ctx, `
		SELECT id, name FROM staff
		WHERE tenant_id = $1 AND is_active = true AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID)
	if err != nil {
		return model.CustomerDetail{}, err
	}
	defer stRows.Close()
	detail.Staff = []model.AdminStaffRef{}
	for stRows.Next() {
		var s model.AdminStaffRef
		if err := stRows.Scan(&s.ID, &s.Name); err != nil {
			return model.CustomerDetail{}, err
		}
		detail.Staff = append(detail.Staff, s)
	}
	if err := stRows.Err(); err != nil {
		return model.CustomerDetail{}, err
	}

	mRows, err := tx.QueryContext(ctx, `
		SELECT id, name, price, duration_minutes FROM menus
		WHERE tenant_id = $1 AND is_active = true AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID)
	if err != nil {
		return model.CustomerDetail{}, err
	}
	defer mRows.Close()
	detail.Menus = []model.AdminMenuRef{}
	for mRows.Next() {
		var m model.AdminMenuRef
		if err := mRows.Scan(&m.ID, &m.Name, &m.Price, &m.DurationMinutes); err != nil {
			return model.CustomerDetail{}, err
		}
		detail.Menus = append(detail.Menus, m)
	}
	if err := mRows.Err(); err != nil {
		return model.CustomerDetail{}, err
	}

	return detail, nil
}
