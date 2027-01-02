package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

const recentReservationsLimit = 20

var jst = time.FixedZone("Asia/Tokyo", 9*60*60)

type AdminReservationRepository interface {
	// ListReservationsByDate returns the 7 days starting at from.
	ListReservationsByDate(ctx context.Context, tenantID string, from time.Time) ([]model.AdminReservation, error)
	// ListRecentReservations returns the newest web reservations.
	ListRecentReservations(ctx context.Context, tenantID string) ([]model.AdminReservation, error)
	// GetSchedule returns what starts in the given days, without cancelled reservations.
	GetSchedule(ctx context.Context, tenantID string, from time.Time, days int) (model.AdminSchedule, error)
	// CompleteReservation saves the treatment record and marks the visit as done.
	CompleteReservation(ctx context.Context, tenantID, reservationID string, input model.VisitInput) (model.AdminReservation, error)
	// ReopenReservation undoes CompleteReservation and deletes the treatment record.
	ReopenReservation(ctx context.Context, tenantID, reservationID string, version int) (model.AdminReservation, error)
	// SaveDraft saves a treatment record draft for a confirmed reservation.
	SaveDraft(ctx context.Context, tenantID, reservationID string, input model.VisitInput) (model.AdminReservation, error)
}

type postgresAdminReservationRepository struct {
	db *sql.DB
}

func NewAdminReservationRepository(db *sql.DB) AdminReservationRepository {
	return &postgresAdminReservationRepository{db: db}
}

func (r *postgresAdminReservationRepository) ListReservationsByDate(ctx context.Context, tenantID string, from time.Time) ([]model.AdminReservation, error) {
	return queryAdminReservations(ctx, r.db, tenantID,
		`AND r.start_at >= $2 AND r.start_at < $3 ORDER BY r.start_at, r.id`,
		from, from.AddDate(0, 0, 7))
}

func (r *postgresAdminReservationRepository) ListRecentReservations(ctx context.Context, tenantID string) ([]model.AdminReservation, error) {
	return queryAdminReservations(ctx, r.db, tenantID,
		`AND r.kind = 'booking' AND r.source = 'web' ORDER BY r.created_at DESC, r.id LIMIT $2`,
		recentReservationsLimit)
}

func (r *postgresAdminReservationRepository) CompleteReservation(ctx context.Context, tenantID, reservationID string, input model.VisitInput) (model.AdminReservation, error) {
	var result model.AdminReservation
	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		current, err := getAdminBooking(ctx, tx, tenantID, reservationID)
		if err != nil {
			return err
		}
		if current.Status == "completed" {
			// Sent again after the answer was lost. Without a key it is an older record.
			var savedKey sql.NullString
			err := tx.QueryRowContext(ctx, `
				SELECT idempotency_key FROM treatment_records
				WHERE tenant_id = $1 AND reservation_id = $2 AND deleted_at IS NULL
			`, tenantID, reservationID).Scan(&savedKey)
			if err != nil {
				return err
			}
			if savedKey.Valid && savedKey.String == input.IdempotencyKey {
				result = current
				return nil
			}
			return ErrInvalidStatus
		}
		if current.Version != input.Version {
			return ErrVersionConflict
		}
		if current.Status != "confirmed" {
			return ErrInvalidStatus
		}

		// A key is for one record only, also after that record was deleted
		var isUsed bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS(SELECT 1 FROM treatment_records WHERE tenant_id = $1 AND idempotency_key = $2)
		`, tenantID, input.IdempotencyKey).Scan(&isUsed); err != nil {
			return err
		}
		if isUsed {
			return ErrInvalidStatus
		}

		if err := validateStaff(ctx, tx, tenantID, input.StaffID); err != nil {
			return err
		}
		if err := validateMenuIDs(ctx, tx, tenantID, input.Items); err != nil {
			return err
		}

		var recordID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO treatment_records (tenant_id, customer_id, staff_id, reservation_id, visited_on, total_price, content, note, counseling_note, idempotency_key)
			SELECT tenant_id, customer_id, $3, id, (start_at AT TIME ZONE 'Asia/Tokyo')::date, $4, $5, $6, $7, $8
			FROM reservations
			WHERE tenant_id = $1 AND id = $2
			RETURNING id
		`, tenantID, reservationID, input.StaffID, input.TotalPrice, input.Content, input.Note, input.CounselingNote, input.IdempotencyKey).Scan(&recordID); err != nil {
			return err
		}

		if err := insertRecordItems(ctx, tx, tenantID, recordID, input.Items); err != nil {
			return err
		}

		if err := deleteDraft(ctx, tx, tenantID, reservationID); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE reservations SET status = 'completed', version = version + 1, updated_at = now()
			WHERE tenant_id = $1 AND id = $2
		`, tenantID, reservationID); err != nil {
			return err
		}

		result, err = getAdminBooking(ctx, tx, tenantID, reservationID)
		return err
	})
	if err != nil {
		return model.AdminReservation{}, err
	}
	return result, nil
}

func (r *postgresAdminReservationRepository) ReopenReservation(ctx context.Context, tenantID, reservationID string, version int) (model.AdminReservation, error) {
	return r.changeStatus(ctx, tenantID, reservationID, version, "completed", "confirmed", deleteRecordAndDraft)
}

// changeStatus moves a booking from one status to another and runs apply in the
// same transaction. When the booking already has the new status nothing changes,
// so pressing the button twice is safe.
func (r *postgresAdminReservationRepository) changeStatus(
	ctx context.Context, tenantID, reservationID string, version int, from, to string,
	apply func(ctx context.Context, tx *sql.Tx, tenantID, reservationID string) error,
) (model.AdminReservation, error) {
	var result model.AdminReservation
	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		current, err := getAdminBooking(ctx, tx, tenantID, reservationID)
		if err != nil {
			return err
		}
		if current.Status == to {
			result = current
			return nil
		}
		if current.Version != version {
			return ErrVersionConflict
		}
		if current.Status != from {
			return ErrInvalidStatus
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE reservations SET status = $3, version = version + 1, updated_at = now()
			WHERE tenant_id = $1 AND id = $2
		`, tenantID, reservationID, to); err != nil {
			return err
		}
		if err := apply(ctx, tx, tenantID, reservationID); err != nil {
			return err
		}
		result, err = getAdminBooking(ctx, tx, tenantID, reservationID)
		return err
	})
	if err != nil {
		return model.AdminReservation{}, err
	}
	return result, nil
}

func deleteTreatmentRecord(ctx context.Context, tx *sql.Tx, tenantID, reservationID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE treatment_record_items i SET deleted_at = now(), updated_at = now()
		FROM treatment_records t
		WHERE t.tenant_id = $1 AND t.reservation_id = $2 AND t.deleted_at IS NULL
		  AND i.tenant_id = t.tenant_id AND i.treatment_record_id = t.id AND i.deleted_at IS NULL
	`, tenantID, reservationID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE treatment_records SET deleted_at = now(), updated_at = now()
		WHERE tenant_id = $1 AND reservation_id = $2 AND deleted_at IS NULL
	`, tenantID, reservationID)
	return err
}

func deleteDraft(ctx context.Context, tx *sql.Tx, tenantID, reservationID string) error {
	_, err := tx.ExecContext(ctx, `
		DELETE FROM treatment_record_drafts WHERE tenant_id = $1 AND reservation_id = $2
	`, tenantID, reservationID)
	return err
}

// deleteRecordAndDraft also deletes the draft: it is still there when the visit was completed
// by the version before drafts, and its old content must not come back.
func deleteRecordAndDraft(ctx context.Context, tx *sql.Tx, tenantID, reservationID string) error {
	if err := deleteTreatmentRecord(ctx, tx, tenantID, reservationID); err != nil {
		return err
	}
	return deleteDraft(ctx, tx, tenantID, reservationID)
}

// getAdminBooking returns ErrNotFound for blocked times too: they are not visits.
func getAdminBooking(ctx context.Context, tx *sql.Tx, tenantID, reservationID string) (model.AdminReservation, error) {
	list, err := queryAdminReservations(ctx, tx, tenantID, `AND r.kind = 'booking' AND r.id = $2`, reservationID)
	if err != nil {
		return model.AdminReservation{}, err
	}
	if len(list) == 0 {
		return model.AdminReservation{}, ErrNotFound
	}
	return list[0], nil
}

// queryAdminReservations reads reservations of one tenant with their items. rest is
// fixed SQL that follows the tenant condition; its parameters start at $2.
// The name and phone number are the customer's current ones, so that a correction
// shows everywhere, also when the phone number was cleared. The email stays as entered: a new one is kept only there.
func queryAdminReservations(ctx context.Context, q sqlQuerier, tenantID, rest string, args ...any) ([]model.AdminReservation, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT r.id, r.kind, r.source, r.status, r.version, r.start_at, r.end_at,
			r.staff_id, s.name, r.is_nominated, COALESCE(c.name_kana, r.guest_name_kana),
			CASE WHEN c.id IS NULL THEN r.guest_phone ELSE c.phone_number END, r.guest_email,
			r.contact_method, r.visit_type, r.request_note, r.total_price, r.created_at,
			r.customer_id, t.id, d.body, ds.name, c.note, c.counseling_note,
			(SELECT to_char(max(p.visited_on), 'YYYY-MM-DD')
			FROM treatment_records p
			LEFT JOIN reservations pr ON pr.tenant_id = p.tenant_id AND pr.id = p.reservation_id
			WHERE p.tenant_id = r.tenant_id AND p.customer_id = r.customer_id AND p.deleted_at IS NULL
				AND CASE WHEN p.reservation_id IS NULL
					THEN p.visited_on < (r.start_at AT TIME ZONE 'Asia/Tokyo')::date
					ELSE pr.start_at < r.start_at END)
		FROM reservations r
		JOIN staff s ON s.tenant_id = r.tenant_id AND s.id = r.staff_id
		LEFT JOIN customers c
			ON c.tenant_id = r.tenant_id AND c.id = r.customer_id AND c.deleted_at IS NULL
		LEFT JOIN treatment_records t
			ON t.tenant_id = r.tenant_id AND t.reservation_id = r.id AND t.deleted_at IS NULL
		LEFT JOIN treatment_record_drafts d
			ON d.tenant_id = r.tenant_id AND d.reservation_id = r.id
		LEFT JOIN staff ds
			ON ds.tenant_id = r.tenant_id AND ds.id = (d.body->>'staffId')::uuid
		WHERE r.tenant_id = $1 AND r.deleted_at IS NULL `+rest,
		append([]any{tenantID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []model.AdminReservation{}
	index := map[string]int{} // reservation id → position in list
	ids := []string{}
	for rows.Next() {
		res := model.AdminReservation{
			Menus:           []model.AdminReservationItem{},
			CounselingNotes: []model.CounselingNoteEntry{},
		}
		var startAt, endAt, createdAt time.Time
		var draftBody []byte
		var draftStaffName, counselingNote sql.NullString
		if err := rows.Scan(
			&res.ID, &res.Kind, &res.Source, &res.Status, &res.Version, &startAt, &endAt,
			&res.StaffID, &res.StaffName, &res.IsNominated, &res.NameKana, &res.Phone, &res.Email,
			&res.ContactMethod, &res.VisitType, &res.RequestNote, &res.TotalPrice, &createdAt,
			&res.CustomerID, &res.TreatmentRecordID, &draftBody, &draftStaffName,
			&res.CustomerNote, &counselingNote, &res.LastVisitedOn,
		); err != nil {
			return nil, err
		}
		res.Date = startAt.In(jst).Format("2006-01-02")
		res.StartTime = startAt.In(jst).Format("15:04")
		res.EndTime = endAt.In(jst).Format("15:04")
		res.CreatedAt = createdAt.In(jst).Format(time.RFC3339)
		if draftBody != nil && res.Status == "confirmed" && res.Kind == "booking" {
			var content model.TreatmentRecordContent
			if err := json.Unmarshal(draftBody, &content); err != nil {
				return nil, err
			}
			res.Draft = &model.AdminReservationDraft{TreatmentRecordContent: content, StaffName: draftStaffName.String}
		}
		if counselingNote.Valid {
			res.CounselingNotes = append(res.CounselingNotes, model.CounselingNoteEntry{Note: counselingNote.String})
		}
		index[res.ID] = len(list)
		ids = append(ids, res.ID)
		list = append(list, res)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return list, nil
	}

	items, err := q.QueryContext(ctx, `
		SELECT reservation_id, menu_id, menu_name, price, duration_minutes
		FROM reservation_items
		WHERE tenant_id = $1 AND reservation_id = ANY($2) AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer items.Close()

	for items.Next() {
		var id string
		var item model.AdminReservationItem
		if err := items.Scan(&id, &item.MenuID, &item.Name, &item.Price, &item.DurationMinutes); err != nil {
			return nil, err
		}
		res := &list[index[id]]
		res.Menus = append(res.Menus, item)
	}
	if err := items.Err(); err != nil {
		return nil, err
	}
	return list, addCounselingNotes(ctx, q, tenantID, list)
}

// addCounselingNotes adds the newest 2 notes of each customer, oldest first. The note without
// a date, which queryAdminReservations has read, counts as the oldest.
func addCounselingNotes(ctx context.Context, q sqlQuerier, tenantID string, list []model.AdminReservation) error {
	customerIDs := []string{}
	for _, res := range list {
		if res.CustomerID != nil {
			customerIDs = append(customerIDs, *res.CustomerID)
		}
	}
	rows, err := q.QueryContext(ctx, `
		SELECT customer_id, counseling_note, to_char(visited_on, 'YYYY-MM-DD')
		FROM (
			SELECT customer_id, counseling_note, visited_on, created_at, id,
				row_number() OVER (PARTITION BY customer_id ORDER BY visited_on DESC, created_at DESC, id DESC) AS n
			FROM treatment_records
			WHERE tenant_id = $1 AND customer_id = ANY($2) AND deleted_at IS NULL AND counseling_note IS NOT NULL
		) newest
		WHERE n <= 2
		ORDER BY visited_on, created_at, id
	`, tenantID, pq.Array(customerIDs))
	if err != nil {
		return err
	}
	defer rows.Close()
	notes := map[string][]model.CounselingNoteEntry{} // by customer id
	for rows.Next() {
		var customerID string
		var entry model.CounselingNoteEntry
		if err := rows.Scan(&customerID, &entry.Note, &entry.VisitedOn); err != nil {
			return err
		}
		notes[customerID] = append(notes[customerID], entry)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range list {
		res := &list[i]
		if res.CustomerID == nil {
			continue
		}
		dated := notes[*res.CustomerID]
		if len(dated) == 2 {
			res.CounselingNotes = nil
		}
		// A new slice for each reservation, because the notes are masked in place
		res.CounselingNotes = append(res.CounselingNotes, dated...)
	}
	return nil
}

func (r *postgresAdminReservationRepository) SaveDraft(ctx context.Context, tenantID, reservationID string, input model.VisitInput) (model.AdminReservation, error) {
	var result model.AdminReservation
	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		current, err := getAdminBooking(ctx, tx, tenantID, reservationID)
		if err != nil {
			return err
		}
		if current.Status != "confirmed" {
			return ErrInvalidStatus
		}

		var hasDraft bool
		var savedKey string
		var savedBody []byte
		err = tx.QueryRowContext(ctx, `
			SELECT idempotency_key, body FROM treatment_record_drafts
			WHERE tenant_id = $1 AND reservation_id = $2
		`, tenantID, reservationID).Scan(&savedKey, &savedBody)
		if err == nil {
			hasDraft = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		newBody, err := json.Marshal(input.TreatmentRecordContent)
		if err != nil {
			return err
		}

		if hasDraft && savedKey == input.IdempotencyKey {
			// Same key: if body also matches, this is a retry — return current unchanged.
			// If body differs, the client has conflicting data.
			var same bool
			if err := tx.QueryRowContext(ctx, `SELECT $1::jsonb = $2::jsonb`, savedBody, newBody).Scan(&same); err != nil {
				return err
			}
			if same {
				result = current
				return nil
			}
			return ErrVersionConflict
		}

		if current.Version != input.Version {
			return ErrVersionConflict
		}

		if err := validateStaff(ctx, tx, tenantID, input.StaffID); err != nil {
			return err
		}
		if err := validateMenuIDs(ctx, tx, tenantID, input.Items); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO treatment_record_drafts (tenant_id, reservation_id, body, idempotency_key)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id, reservation_id) DO UPDATE
			SET body = $3, idempotency_key = $4, updated_at = now()
		`, tenantID, reservationID, newBody, input.IdempotencyKey); err != nil {
			return err
		}

		// Bump version so that others cannot complete without seeing this draft.
		if _, err := tx.ExecContext(ctx, `
			UPDATE reservations SET version = version + 1, updated_at = now()
			WHERE tenant_id = $1 AND id = $2
		`, tenantID, reservationID); err != nil {
			return err
		}

		result, err = getAdminBooking(ctx, tx, tenantID, reservationID)
		return err
	})
	if err != nil {
		return model.AdminReservation{}, err
	}
	return result, nil
}

// GetSchedule reads everything in one transaction, so that it is from the same moment.
func (r *postgresAdminReservationRepository) GetSchedule(ctx context.Context, tenantID string, from time.Time, days int) (model.AdminSchedule, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return model.AdminSchedule{}, err
	}
	defer tx.Rollback() //nolint:errcheck

	schedule := model.AdminSchedule{ClosedWeekdays: []int{}, Staff: []model.AdminScheduleStaff{}}
	var closedWeekdays pq.Int64Array
	err = tx.QueryRowContext(ctx, `
		SELECT to_char(open_time, 'HH24:MI'), to_char(close_time, 'HH24:MI'), closed_weekdays
		FROM tenant_booking_settings WHERE tenant_id = $1
	`, tenantID).Scan(&schedule.OpenTime, &schedule.CloseTime, &closedWeekdays)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AdminSchedule{}, ErrNotFound
	}
	if err != nil {
		return model.AdminSchedule{}, err
	}
	for _, weekday := range closedWeekdays {
		schedule.ClosedWeekdays = append(schedule.ClosedWeekdays, int(weekday))
	}

	schedule.Reservations, err = queryAdminReservations(ctx, tx, tenantID,
		`AND r.start_at >= $2 AND r.start_at < $3 AND r.status <> 'cancelled' ORDER BY r.start_at, r.id`,
		from, from.AddDate(0, 0, days))
	if err != nil {
		return model.AdminSchedule{}, err
	}

	// Someone who has left still has a row while there are reservations in it
	staffIDs := []string{}
	for _, res := range schedule.Reservations {
		staffIDs = append(staffIDs, res.StaffID)
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, name FROM staff
		WHERE tenant_id = $1 AND ((is_active AND deleted_at IS NULL) OR id = ANY($2))
		ORDER BY created_at, id
	`, tenantID, pq.Array(staffIDs))
	if err != nil {
		return model.AdminSchedule{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var member model.AdminScheduleStaff
		if err := rows.Scan(&member.ID, &member.Name); err != nil {
			return model.AdminSchedule{}, err
		}
		schedule.Staff = append(schedule.Staff, member)
	}
	return schedule, rows.Err()
}
