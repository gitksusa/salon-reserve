package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"github.com/gitksusa/salon-reserve/backend/internal/booking"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

var ErrNotFound = errors.New("not found")
var ErrMenuChanged = errors.New("menu changed")
var ErrSlotUnavailable = errors.New("slot unavailable")
var ErrPhoneOnly = errors.New("phone only")
var ErrLimitReached = errors.New("limit reached")
var ErrBusy = errors.New("busy")
var ErrTooManyMenus = errors.New("too many menus")
var ErrVersionConflict = errors.New("version conflict")
var ErrInvalidStatus = errors.New("invalid status")
var ErrStaffNotFound = errors.New("staff not found")
var ErrMenuNotFound = errors.New("menu not found")
var ErrCustomerExists = errors.New("customer exists")
var ErrStaffUnavailable = errors.New("staff unavailable")

// sqlQuerier abstracts *sql.DB and *sql.Tx so SQL helpers can be shared.
type sqlQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type PublicRepository interface {
	GetPublicTenant(ctx context.Context, slug string) (*model.PublicTenant, error)
	GetAvailabilitySettings(ctx context.Context, slug string) (*model.AvailabilitySettings, error)
	GetMenusForAvailability(ctx context.Context, tenantID string, menuIDs []string) ([]model.MenuAvail, error)
	GetActiveStaffIDs(ctx context.Context, tenantID string) ([]string, error)
	GetReservationsInWindow(ctx context.Context, tenantID string, from, to time.Time) ([]model.ReservationBusy, error)
	CheckNominatedStaff(ctx context.Context, tenantID string, isEnabled bool, staffID string) error
	CreateReservation(ctx context.Context, input model.CreateReservationInput, now func() time.Time) (model.ReservationInfo, bool, error)
}

type postgresPublicRepository struct {
	db *sql.DB
}

func NewPublicRepository(db *sql.DB) PublicRepository {
	return &postgresPublicRepository{db: db}
}

// ---------- shared internal helpers (accept sqlQuerier) ----------

func queryMenuRows(ctx context.Context, q sqlQuerier, tenantID string, menuIDs []string) ([]model.MenuRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, name, price, duration_minutes
		FROM menus
		WHERE tenant_id = $1 AND id = ANY($2) AND is_active = true AND deleted_at IS NULL
	`, tenantID, pq.Array(menuIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []model.MenuRow{}
	for rows.Next() {
		var m model.MenuRow
		if err := rows.Scan(&m.ID, &m.Name, &m.Price, &m.DurationMinutes); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// queryActiveStaffIDs returns active staff IDs ordered by (created_at, id).
func queryActiveStaffIDs(ctx context.Context, q sqlQuerier, tenantID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id FROM staff
		WHERE tenant_id = $1 AND is_active = true AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func queryReservationsInWindow(ctx context.Context, q sqlQuerier, tenantID string, from, to time.Time) ([]model.ReservationBusy, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT staff_id, start_at, end_at
		FROM reservations
		WHERE tenant_id = $1
		  AND status IN ('confirmed', 'completed')
		  AND deleted_at IS NULL
		  AND start_at < $3
		  AND end_at > $2
	`, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.ReservationBusy
	for rows.Next() {
		var rb model.ReservationBusy
		if err := rows.Scan(&rb.StaffID, &rb.StartAt, &rb.EndAt); err != nil {
			return nil, err
		}
		list = append(list, rb)
	}
	return list, rows.Err()
}

// ---------- public methods ----------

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
	var isStaffSelectionEnabled bool
	var maxActive int
	err = r.db.QueryRowContext(ctx, `
		SELECT to_char(open_time, 'HH24:MI'), to_char(close_time, 'HH24:MI'), closed_weekdays,
		       is_staff_selection_enabled, max_active_reservations
		FROM tenant_booking_settings
		WHERE tenant_id = $1
	`, tenantID).Scan(&openTime, &closeTime, &closedWeekdays, &isStaffSelectionEnabled, &maxActive)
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
			OpenTime:                openTime,
			CloseTime:               closeTime,
			ClosedWeekdays:          cwInts,
			IsStaffSelectionEnabled: isStaffSelectionEnabled && len(staff) >= 2,
			MaxActiveReservations:   maxActive,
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

func (r *postgresPublicRepository) GetAvailabilitySettings(ctx context.Context, slug string) (*model.AvailabilitySettings, error) {
	var s model.AvailabilitySettings
	var cw pq.Int64Array
	err := r.db.QueryRowContext(ctx, `
		SELECT
			t.id,
			EXTRACT(EPOCH FROM bs.open_time)::int / 60,
			EXTRACT(EPOCH FROM bs.close_time)::int / 60,
			bs.closed_weekdays,
			bs.web_cutoff_hours,
			bs.is_staff_selection_enabled
		FROM tenants t
		JOIN tenant_booking_settings bs ON bs.tenant_id = t.id
		WHERE t.slug = $1 AND t.deleted_at IS NULL
	`, slug).Scan(&s.TenantID, &s.OpenMinutes, &s.CloseMinutes, &cw, &s.CutoffHours, &s.IsStaffSelectionEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.ClosedWeekdays = make([]int, len(cw))
	for i, v := range cw {
		s.ClosedWeekdays[i] = int(v)
	}
	return &s, nil
}

func (r *postgresPublicRepository) CheckNominatedStaff(ctx context.Context, tenantID string, isEnabled bool, staffID string) error {
	return checkNominatedStaff(ctx, r.db, tenantID, isEnabled, staffID)
}

// checkNominatedStaff returns ErrStaffUnavailable unless the shop lets customers choose
// and this person is active there. isEnabled is the setting read by the caller.
func checkNominatedStaff(ctx context.Context, q sqlQuerier, tenantID string, isEnabled bool, staffID string) error {
	if !isEnabled {
		return ErrStaffUnavailable
	}
	var exists bool
	err := q.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM staff
			WHERE tenant_id = $1 AND id = $2 AND is_active = true AND deleted_at IS NULL
		)
	`, tenantID, staffID).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return ErrStaffUnavailable
	}
	return nil
}

func (r *postgresPublicRepository) GetMenusForAvailability(ctx context.Context, tenantID string, menuIDs []string) ([]model.MenuAvail, error) {
	rows, err := queryMenuRows(ctx, r.db, tenantID, menuIDs)
	if err != nil {
		return nil, err
	}
	out := make([]model.MenuAvail, len(rows))
	for i, m := range rows {
		out[i] = model.MenuAvail{Price: m.Price, DurationMinutes: m.DurationMinutes}
	}
	return out, nil
}

func (r *postgresPublicRepository) GetActiveStaffIDs(ctx context.Context, tenantID string) ([]string, error) {
	return queryActiveStaffIDs(ctx, r.db, tenantID)
}

func (r *postgresPublicRepository) GetReservationsInWindow(ctx context.Context, tenantID string, from, to time.Time) ([]model.ReservationBusy, error) {
	return queryReservationsInWindow(ctx, r.db, tenantID, from, to)
}

// ---------- CreateReservation ----------

// CreateReservation confirms a web reservation in one transaction. The bool is
// true when a reservation was created, and false when the idempotency key had
// already been used and the earlier reservation is returned. The caller sets the
// time limit on ctx, and ErrBusy is returned when it runs out.
func (r *postgresPublicRepository) CreateReservation(ctx context.Context, input model.CreateReservationInput, now func() time.Time) (model.ReservationInfo, bool, error) {
	info, created, err := r.createReservation(ctx, input, now)
	switch {
	case err == nil:
		return info, created, nil
	case hasSQLState(err, "23P01"): // overlap refused by the database
		return model.ReservationInfo{}, false, ErrSlotUnavailable
	case hasSQLState(err, "55P03"), errors.Is(ctx.Err(), context.DeadlineExceeded):
		return model.ReservationInfo{}, false, ErrBusy
	}
	return model.ReservationInfo{}, false, err
}

func (r *postgresPublicRepository) createReservation(ctx context.Context, input model.CreateReservationInput, now func() time.Time) (model.ReservationInfo, bool, error) {
	// READ COMMITTED is required: after waiting for the lock below, each query
	// must see the reservation that was committed in the meantime.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	defer tx.Rollback() //nolint

	// Step 1: set lock_timeout
	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
		return model.ReservationInfo{}, false, err
	}

	// Step 2: lock booking settings
	var openMin, closeMin, cutoffHours, maxActive int
	var cwArr pq.Int64Array
	var isStaffSelectionEnabled bool
	err = tx.QueryRowContext(ctx, `
		SELECT
			EXTRACT(EPOCH FROM open_time)::int / 60,
			EXTRACT(EPOCH FROM close_time)::int / 60,
			closed_weekdays,
			web_cutoff_hours,
			max_active_reservations,
			is_staff_selection_enabled
		FROM tenant_booking_settings
		WHERE tenant_id = $1
		FOR UPDATE
	`, input.TenantID).Scan(&openMin, &closeMin, &cwArr, &cutoffHours, &maxActive, &isStaffSelectionEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ReservationInfo{}, false, ErrNotFound
	}
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	// The tenant may have been deleted while waiting for the lock
	var tenantExists bool
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM tenants WHERE id = $1 AND deleted_at IS NULL)
	`, input.TenantID).Scan(&tenantExists)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	if !tenantExists {
		return model.ReservationInfo{}, false, ErrNotFound
	}
	closedWD := make([]int, len(cwArr))
	for i, v := range cwArr {
		closedWD[i] = int(v)
	}

	// Step 3: get current time after lock
	nowTime := now()

	// Step 4: idempotency check
	existing, err := findReservationByIdemKey(ctx, tx, input.TenantID, input.IdempotencyKey)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	if existing != nil {
		return *existing, false, nil
	}

	// Step 5: re-read menus
	orderedMenus, totalMinutes, totalPrice, err := loadMenusForBooking(ctx, tx, input.TenantID, input.MenuIDs)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	if totalMinutes != input.TotalMinutes || totalPrice != input.TotalPrice {
		return model.ReservationInfo{}, false, ErrMenuChanged
	}

	// Step 6: the nominated staff member only, or everyone active in created_at, id order
	isNominated := input.NominatedStaffID != ""
	staffIDs := []string{input.NominatedStaffID}
	if isNominated {
		err = checkNominatedStaff(ctx, tx, input.TenantID, isStaffSelectionEnabled, input.NominatedStaffID)
	} else {
		staffIDs, err = queryActiveStaffIDs(ctx, tx, input.TenantID)
	}
	if err != nil {
		return model.ReservationInfo{}, false, err
	}

	// Step 7: check slot availability
	endAt := input.StartAt.Add(time.Duration(totalMinutes) * time.Minute)
	resvs, err := queryReservationsInWindow(ctx, tx, input.TenantID, input.StartAt, endAt)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	params := booking.Params{
		Now:            nowTime,
		OpenMinutes:    openMin,
		CloseMinutes:   closeMin,
		ClosedWeekdays: closedWD,
		CutoffHours:    cutoffHours,
		TotalMinutes:   totalMinutes,
		Busy:           booking.BusyByStaff(staffIDs, resvs),
	}
	switch booking.SlotResult(params, input.StartAt) {
	case booking.StatusClosed, booking.StatusFull:
		return model.ReservationInfo{}, false, ErrSlotUnavailable
	case booking.StatusPhone:
		return model.ReservationInfo{}, false, ErrPhoneOnly
	}

	// Step 8: find or create customer
	customerID, err := findOrCreateCustomer(ctx, tx, input.TenantID, input.Phone, input.NameKana, input.Email)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}

	// Step 9: count future reservations
	var activeCount int
	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM reservations
		WHERE tenant_id = $1 AND customer_id = $2
		  AND kind = 'booking' AND status = 'confirmed'
		  AND deleted_at IS NULL AND start_at > $3
	`, input.TenantID, customerID, nowTime).Scan(&activeCount)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	if activeCount >= maxActive {
		return model.ReservationInfo{}, false, ErrLimitReached
	}

	// Step 10: pick the first free staff member
	staffID, ok := booking.FirstFreeStaff(params, staffIDs, input.StartAt)
	if !ok {
		return model.ReservationInfo{}, false, ErrSlotUnavailable
	}

	// Step 11: insert reservation
	var reservationID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO reservations (
			tenant_id, customer_id, staff_id, kind, source, status,
			is_nominated, start_at, end_at, total_price,
			guest_name_kana, guest_phone, guest_email,
			contact_method, visit_type, request_note, idempotency_key
		) VALUES ($1,$2,$3,'booking','web','confirmed',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING id
	`, input.TenantID, customerID, staffID, isNominated,
		input.StartAt, endAt, totalPrice,
		input.NameKana, input.Phone, input.Email,
		input.ContactMethod, input.VisitType, input.RequestNote, input.IdempotencyKey,
	).Scan(&reservationID)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}

	// Step 12: insert reservation items in selection order using clock_timestamp()
	for _, m := range orderedMenus {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO reservation_items (tenant_id, reservation_id, menu_id, menu_name, price, duration_minutes, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp())
		`, input.TenantID, reservationID, m.ID, m.Name, m.Price, m.DurationMinutes)
		if err != nil {
			return model.ReservationInfo{}, false, err
		}
	}

	// Build the response from what was saved, before the commit: nothing may
	// fail after it, or the customer would see an error for a real reservation.
	info, err := findReservationByIdemKey(ctx, tx, input.TenantID, input.IdempotencyKey)
	if err != nil {
		return model.ReservationInfo{}, false, err
	}
	if info == nil {
		return model.ReservationInfo{}, false, errors.New("saved reservation not found")
	}

	// Step 13: commit
	if err := tx.Commit(); err != nil {
		return model.ReservationInfo{}, false, err
	}
	return *info, true, nil
}

// ---------- helpers used only inside CreateReservation ----------

// findReservationByIdemKey also finds deleted reservations, because their keys
// still count for the unique index.
func findReservationByIdemKey(ctx context.Context, q sqlQuerier, tenantID, idemKey string) (*model.ReservationInfo, error) {
	var reservationID, staffName string
	var startAt, endAt time.Time
	var totalPrice int
	var isNominated bool
	err := q.QueryRowContext(ctx, `
		SELECT r.id, s.name, r.start_at, r.end_at, r.total_price, r.is_nominated
		FROM reservations r
		JOIN staff s ON s.tenant_id = r.tenant_id AND s.id = r.staff_id
		WHERE r.tenant_id = $1 AND r.idempotency_key = $2
	`, tenantID, idemKey).Scan(&reservationID, &staffName, &startAt, &endAt, &totalPrice, &isNominated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	items, totalMinutes, err := getReservationItems(ctx, q, tenantID, reservationID)
	if err != nil {
		return nil, err
	}

	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	startJST := startAt.In(jst)
	endJST := endAt.In(jst)
	info := &model.ReservationInfo{
		Date:         startJST.Format("2006-01-02"),
		StartTime:    startJST.Format("15:04"),
		EndTime:      endJST.Format("15:04"),
		StaffName:    staffName,
		IsNominated:  isNominated,
		Menus:        items,
		TotalMinutes: totalMinutes,
		TotalPrice:   totalPrice,
	}
	return info, nil
}

func getReservationItems(ctx context.Context, q sqlQuerier, tenantID, reservationID string) ([]model.ReservationItem, int, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT menu_name, price, duration_minutes
		FROM reservation_items
		WHERE tenant_id = $1 AND reservation_id = $2 AND deleted_at IS NULL
		ORDER BY created_at
	`, tenantID, reservationID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []model.ReservationItem
	totalMinutes := 0
	for rows.Next() {
		var item model.ReservationItem
		if err := rows.Scan(&item.Name, &item.Price, &item.DurationMinutes); err != nil {
			return nil, 0, err
		}
		totalMinutes += item.DurationMinutes
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if items == nil {
		items = []model.ReservationItem{}
	}
	return items, totalMinutes, nil
}

// loadMenusForBooking returns the menus, totalMinutes and totalPrice.
// Ordering follows input.MenuIDs. Returns ErrMenuChanged if count mismatches.
func loadMenusForBooking(ctx context.Context, q sqlQuerier, tenantID string, menuIDs []string) ([]model.MenuRow, int, int, error) {
	rows, err := queryMenuRows(ctx, q, tenantID, menuIDs)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(rows) != len(menuIDs) {
		return nil, 0, 0, ErrMenuChanged
	}
	menuMap := make(map[string]model.MenuRow, len(rows))
	for _, m := range rows {
		menuMap[m.ID] = m
	}
	orderedMenus := make([]model.MenuRow, len(menuIDs))
	totalMinutes := 0
	totalPrice := 0
	for i, id := range menuIDs {
		m, ok := menuMap[id]
		if !ok {
			return nil, 0, 0, ErrMenuChanged
		}
		orderedMenus[i] = m
		totalMinutes += m.DurationMinutes
		totalPrice += m.Price
	}
	return orderedMenus, totalMinutes, totalPrice, nil
}

func findOrCreateCustomer(ctx context.Context, tx *sql.Tx, tenantID, phone, nameKana, email string) (string, error) {
	var customerID string
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM customers
		WHERE tenant_id = $1 AND phone_number = $2 AND name_kana = $3 AND deleted_at IS NULL
	`, tenantID, phone, nameKana).Scan(&customerID)
	if err == nil {
		return customerID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	// Create new customer
	err = tx.QueryRowContext(ctx, `
		INSERT INTO customers (tenant_id, name_kana, phone_number, email)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, tenantID, nameKana, phone, email).Scan(&customerID)
	return customerID, err
}

func hasSQLState(err error, code string) bool {
	var pgErr *pq.Error
	return errors.As(err, &pgErr) && string(pgErr.Code) == code
}

// DescribeDBError returns the SQLSTATE and constraint name, or only the error
// type. Database messages can contain what the customer typed, so they are not
// logged.
func DescribeDBError(err error) string {
	var pgErr *pq.Error
	if errors.As(err, &pgErr) {
		return fmt.Sprintf("SQLSTATE %s constraint %q", pgErr.Code, pgErr.Constraint)
	}
	return fmt.Sprintf("%T", err)
}
