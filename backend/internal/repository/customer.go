package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

type CustomerRepository interface {
	SearchCustomers(ctx context.Context, tenantID string, search model.CustomerSearch) ([]model.CustomerSummary, bool, []model.KanaRow, error)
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

// kanaOrder sorts ガ with カ and ヴ with ウ. The default order of the database has
// them after all others.
const kanaOrder = `c.name_kana COLLATE "ja-x-icu", c.id`

// customerOrders has one entry for each of model.CustomerSorts. Customers without
// a visit are always the last.
var customerOrders = map[string]string{
	model.SortKana:        kanaOrder,
	model.SortVisitedDesc: `max(tr.visited_on) DESC NULLS LAST, ` + kanaOrder,
	model.SortVisitedAsc:  `max(tr.visited_on) ASC NULLS LAST, ` + kanaOrder,
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// containsPattern returns a LIKE pattern in which %, _ and \ are plain characters.
func containsPattern(s string) string {
	return "%" + likeEscaper.Replace(s) + "%"
}

var kanaRowNames = []string{"ア", "カ", "サ", "タ", "ナ", "ハ", "マ", "ヤ", "ラ", "ワ"}

// kanaRowOf returns the row of the kana table that a character is in, or "".
func kanaRowOf(ch string) string {
	switch {
	case "ァ" <= ch && ch <= "オ", ch == "ヴ":
		return "ア"
	case "カ" <= ch && ch <= "ゴ", ch == "ヵ", ch == "ヶ":
		return "カ"
	case "サ" <= ch && ch <= "ゾ":
		return "サ"
	case "タ" <= ch && ch <= "ド":
		return "タ"
	case "ナ" <= ch && ch <= "ノ":
		return "ナ"
	case "ハ" <= ch && ch <= "ポ":
		return "ハ"
	case "マ" <= ch && ch <= "モ":
		return "マ"
	case "ャ" <= ch && ch <= "ヨ":
		return "ヤ"
	case "ラ" <= ch && ch <= "ロ":
		return "ラ"
	case "ヮ" <= ch && ch <= "ン":
		return "ワ"
	}
	return ""
}

// SearchCustomers returns one page of customers and whether there are more. Only
// when they are sorted by kana, it also returns where each row begins.
func (r *postgresCustomerRepository) SearchCustomers(ctx context.Context, tenantID string, search model.CustomerSearch) ([]model.CustomerSummary, bool, []model.KanaRow, error) {
	args := []any{tenantID}
	where := ""
	switch {
	case search.Phone != "" && search.ExactPhone:
		args = append(args, search.Phone)
		where = `AND c.phone_number = $2`
	case search.Phone != "":
		args = append(args, containsPattern(search.Phone))
		where = `AND c.phone_number LIKE $2`
	case search.NameKana != "":
		// Spaces are ignored, including the full-width one
		args = append(args, containsPattern(search.NameKana), containsPattern(search.Name))
		where = `AND (translate(c.name_kana, ' 　', '') LIKE $2 OR translate(normalize(c.name, NFKC), ' ', '') LIKE $3)`
	}

	order, ok := customerOrders[search.Sort]
	if !ok {
		return nil, false, nil, fmt.Errorf("unknown sort %q", search.Sort)
	}
	limit := fmt.Sprintf("LIMIT %d OFFSET %d", customersPerPage+1, (search.Page-1)*customersPerPage)

	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.name_kana, c.name, c.phone_number,
			to_char(max(tr.visited_on), 'YYYY-MM-DD'), count(tr.id)
		FROM customers c
		LEFT JOIN treatment_records tr ON tr.tenant_id = c.tenant_id AND tr.customer_id = c.id AND tr.deleted_at IS NULL
		WHERE c.tenant_id = $1 AND c.deleted_at IS NULL `+where+`
		GROUP BY c.id
		ORDER BY `+order+`
		`+limit, args...)
	if err != nil {
		return nil, false, nil, err
	}
	defer rows.Close()

	list := []model.CustomerSummary{}
	for rows.Next() {
		var c model.CustomerSummary
		if err := rows.Scan(&c.ID, &c.NameKana, &c.Name, &c.Phone, &c.LastVisitedOn, &c.VisitCount); err != nil {
			return nil, false, nil, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, false, nil, err
	}

	hasNext := len(list) > customersPerPage
	if hasNext {
		list = list[:customersPerPage]
	}

	kanaRows := []model.KanaRow{}
	if search.Sort == model.SortKana {
		kanaRows, err = r.readKanaRows(ctx, where, args)
	}
	return list, hasNext, kanaRows, err
}

// readKanaRows finds the first customer of each row that has any, in the same list
// as SearchCustomers. where and args are the conditions of that list.
func (r *postgresCustomerRepository) readKanaRows(ctx context.Context, where string, args []any) ([]model.KanaRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT left(name_kana, 1), min(n), (array_agg(id ORDER BY n))[1]
		FROM (
			SELECT c.id, c.name_kana, row_number() OVER (ORDER BY `+kanaOrder+`) AS n
			FROM customers c
			WHERE c.tenant_id = $1 AND c.deleted_at IS NULL `+where+`
		) numbered
		GROUP BY 1
		ORDER BY 2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	first := map[string]model.KanaRow{}
	for rows.Next() {
		var initial, customerID string
		var n int // from 1
		if err := rows.Scan(&initial, &n, &customerID); err != nil {
			return nil, err
		}
		name := kanaRowOf(initial)
		if _, ok := first[name]; !ok {
			first[name] = model.KanaRow{Row: name, Page: (n-1)/customersPerPage + 1, CustomerID: customerID}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	kanaRows := []model.KanaRow{}
	for _, name := range kanaRowNames {
		if row, ok := first[name]; ok {
			kanaRows = append(kanaRows, row)
		}
	}
	return kanaRows, nil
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
