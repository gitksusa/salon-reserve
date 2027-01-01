package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

type CustomerRepository interface {
	SearchCustomers(ctx context.Context, tenantID string, search model.CustomerSearch) ([]model.CustomerSummary, bool, error)
	GetCustomer(ctx context.Context, tenantID, customerID string, now time.Time) (model.CustomerDetail, error)
	UpdateCustomer(ctx context.Context, tenantID, customerID string, input model.CustomerInput) (model.CustomerInfo, []model.CustomerSamePhone, error)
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
		where = `AND (translate(c.name_kana, ' 　', '') LIKE $4 OR translate(normalize(c.name, NFKC), ' ', '') LIKE $5)`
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

// readCustomerAndSamePhone reads one customer's info and other customers sharing
// the same phone number. It is shared between GetCustomer and UpdateCustomer.
func readCustomerAndSamePhone(ctx context.Context, q sqlQuerier, tenantID, customerID string) (model.CustomerInfo, []model.CustomerSamePhone, error) {
	var customer model.CustomerInfo
	err := q.QueryRowContext(ctx, `
		SELECT id, name_kana, name, phone_number, email, counseling_note, note, `+updatedAtSQL("c")+`
		FROM customers c
		WHERE c.tenant_id = $1 AND c.id = $2 AND c.deleted_at IS NULL
	`, tenantID, customerID).Scan(
		&customer.ID, &customer.NameKana, &customer.Name,
		&customer.Phone, &customer.Email, &customer.CounselingNote, &customer.Note, &customer.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.CustomerInfo{}, nil, ErrNotFound
	}
	if err != nil {
		return model.CustomerInfo{}, nil, err
	}

	samePhone := []model.CustomerSamePhone{}
	if customer.Phone != nil {
		spRows, err := q.QueryContext(ctx, `
			SELECT id, name_kana
			FROM customers
			WHERE tenant_id = $1 AND phone_number = $2 AND name_kana != $3 AND deleted_at IS NULL
			ORDER BY name_kana, id
		`, tenantID, *customer.Phone, customer.NameKana)
		if err != nil {
			return model.CustomerInfo{}, nil, err
		}
		defer spRows.Close()
		for spRows.Next() {
			var c model.CustomerSamePhone
			if err := spRows.Scan(&c.ID, &c.NameKana); err != nil {
				return model.CustomerInfo{}, nil, err
			}
			samePhone = append(samePhone, c)
		}
		if err := spRows.Err(); err != nil {
			return model.CustomerInfo{}, nil, err
		}
	}

	return customer, samePhone, nil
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

	detail.Customer, detail.SamePhone, err = readCustomerAndSamePhone(ctx, tx, tenantID, customerID)
	if err != nil {
		return model.CustomerDetail{}, err
	}

	upcoming, err := queryAdminReservations(ctx, tx, tenantID,
		`AND r.kind = 'booking' AND r.status = 'confirmed' AND r.customer_id = $2 AND r.end_at > $3 ORDER BY r.start_at, r.id`,
		customerID, now)
	if err != nil {
		return model.CustomerDetail{}, err
	}
	detail.Upcoming = upcoming

	records, err := readRecordsByCustomer(ctx, tx, tenantID, customerID)
	if err != nil {
		return model.CustomerDetail{}, err
	}
	detail.Records = records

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

func (r *postgresCustomerRepository) UpdateCustomer(ctx context.Context, tenantID, customerID string, input model.CustomerInput) (model.CustomerInfo, []model.CustomerSamePhone, error) {
	var customer model.CustomerInfo
	var samePhone []model.CustomerSamePhone

	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		var currentUpdatedAt string
		err := tx.QueryRowContext(ctx, `
			SELECT `+updatedAtSQL("c")+`
			FROM customers c
			WHERE c.tenant_id = $1 AND c.id = $2 AND c.deleted_at IS NULL
		`, tenantID, customerID).Scan(&currentUpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		if currentUpdatedAt != input.UpdatedAt {
			return ErrVersionConflict
		}

		query := `UPDATE customers SET name_kana = $3, name = $4, counseling_note = $5, note = $6, updated_at = clock_timestamp()`
		args := []any{tenantID, customerID, input.NameKana, input.Name, input.CounselingNote, input.Note}

		if input.UpdatePhone {
			args = append(args, input.Phone)
			query += `, phone_number = $` + strconv.Itoa(len(args))
		}
		if input.UpdateEmail {
			args = append(args, input.Email)
			query += `, email = $` + strconv.Itoa(len(args))
		}
		query += ` WHERE tenant_id = $1 AND id = $2`

		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			if hasSQLState(err, "23505") {
				return ErrCustomerExists
			}
			return err
		}

		var cerr error
		customer, samePhone, cerr = readCustomerAndSamePhone(ctx, tx, tenantID, customerID)
		return cerr
	})

	return customer, samePhone, err
}
