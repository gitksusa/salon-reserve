package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

// updatedAtSQL returns a SQL expression that formats the updated_at column of
// the given table alias as an RFC 3339-like string with microsecond precision.
func updatedAtSQL(alias string) string {
	return `to_char(` + alias + `.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`
}

// treatmentRecordCols is the SELECT column list for reading a treatment record.
var treatmentRecordCols = `tr.id, to_char(tr.visited_on, 'YYYY-MM-DD'), tr.staff_id, s.name, tr.total_price,
	tr.content, tr.note, tr.counseling_note, r.request_note, tr.reservation_id, ` + updatedAtSQL("tr") + `,
	to_char(r.start_at AT TIME ZONE 'Asia/Tokyo', 'HH24:MI'),
	to_char(r.end_at AT TIME ZONE 'Asia/Tokyo', 'HH24:MI'), r.version`

const treatmentRecordFrom = `FROM treatment_records tr
JOIN staff s ON s.tenant_id = tr.tenant_id AND s.id = tr.staff_id
LEFT JOIN reservations r ON r.tenant_id = tr.tenant_id AND r.id = tr.reservation_id`

func scanRecord(row interface{ Scan(dest ...any) error }) (model.TreatmentRecord, error) {
	var rec model.TreatmentRecord
	rec.Items = []model.TreatmentRecordItem{}
	err := row.Scan(
		&rec.ID, &rec.VisitedOn, &rec.StaffID, &rec.StaffName, &rec.TotalPrice,
		&rec.Content, &rec.Note, &rec.CounselingNote, &rec.RequestNote, &rec.ReservationID, &rec.UpdatedAt,
		&rec.StartTime, &rec.EndTime, &rec.ReservationVersion,
	)
	return rec, err
}

// readOneRecord reads one treatment record and its items using q.
func readOneRecord(ctx context.Context, q sqlQuerier, tenantID, recordID string) (model.TreatmentRecord, error) {
	rec, err := scanRecord(q.QueryRowContext(ctx, `SELECT `+treatmentRecordCols+` `+treatmentRecordFrom+`
		WHERE tr.tenant_id = $1 AND tr.id = $2 AND tr.deleted_at IS NULL
	`, tenantID, recordID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.TreatmentRecord{}, ErrNotFound
	}
	if err != nil {
		return model.TreatmentRecord{}, err
	}

	irows, err := q.QueryContext(ctx, `
		SELECT menu_id, menu_name, price, duration_minutes
		FROM treatment_record_items
		WHERE tenant_id = $1 AND treatment_record_id = $2 AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID, rec.ID)
	if err != nil {
		return model.TreatmentRecord{}, err
	}
	defer irows.Close()
	for irows.Next() {
		var item model.TreatmentRecordItem
		if err := irows.Scan(&item.MenuID, &item.Name, &item.Price, &item.DurationMinutes); err != nil {
			return model.TreatmentRecord{}, err
		}
		rec.Items = append(rec.Items, item)
	}
	if err := irows.Err(); err != nil {
		return model.TreatmentRecord{}, err
	}

	if rec.ReservationID != nil {
		rirows, err := q.QueryContext(ctx, `
			SELECT menu_id, menu_name, price
			FROM reservation_items
			WHERE tenant_id = $1 AND reservation_id = $2 AND deleted_at IS NULL
			ORDER BY created_at, id
		`, tenantID, *rec.ReservationID)
		if err != nil {
			return model.TreatmentRecord{}, err
		}
		defer rirows.Close()
		reserved := []model.ReservedItem{}
		for rirows.Next() {
			var item model.ReservedItem
			if err := rirows.Scan(&item.MenuID, &item.Name, &item.Price); err != nil {
				return model.TreatmentRecord{}, err
			}
			reserved = append(reserved, item)
		}
		if err := rirows.Err(); err != nil {
			return model.TreatmentRecord{}, err
		}
		rec.ReservedItems = reserved
		rec.IsItemAdded, rec.IsItemChanged = compareItems(reserved, rec.Items)
	}

	return rec, nil
}

// readRecordsByCustomer reads all treatment records for a customer (newest first),
// including their items. Items are in insertion order.
func readRecordsByCustomer(ctx context.Context, q sqlQuerier, tenantID, customerID string) ([]model.TreatmentRecord, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+treatmentRecordCols+` `+treatmentRecordFrom+`
		WHERE tr.tenant_id = $1 AND tr.customer_id = $2 AND tr.deleted_at IS NULL
		ORDER BY tr.visited_on DESC, tr.created_at DESC, tr.id
	`, tenantID, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := []model.TreatmentRecord{}
	recIndex := map[string]int{}
	recIDs := []string{}
	resvIDSet := map[string]bool{}
	resvIDs := []string{}
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		recIndex[rec.ID] = len(records)
		recIDs = append(recIDs, rec.ID)
		if rec.ReservationID != nil && !resvIDSet[*rec.ReservationID] {
			resvIDSet[*rec.ReservationID] = true
			resvIDs = append(resvIDs, *rec.ReservationID)
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(recIDs) == 0 {
		return records, nil
	}

	irows, err := q.QueryContext(ctx, `
		SELECT treatment_record_id, menu_id, menu_name, price, duration_minutes
		FROM treatment_record_items
		WHERE tenant_id = $1 AND treatment_record_id = ANY($2) AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID, pq.Array(recIDs))
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var recID string
		var item model.TreatmentRecordItem
		if err := irows.Scan(&recID, &item.MenuID, &item.Name, &item.Price, &item.DurationMinutes); err != nil {
			return nil, err
		}
		idx := recIndex[recID]
		records[idx].Items = append(records[idx].Items, item)
	}
	if err := irows.Err(); err != nil {
		return nil, err
	}

	if len(resvIDs) == 0 {
		return records, nil
	}

	// Bulk-fetch reservation items for comparison (one query, not one per record).
	resvItemMap := map[string][]model.ReservedItem{}
	for _, id := range resvIDs {
		resvItemMap[id] = []model.ReservedItem{}
	}
	rirows, err := q.QueryContext(ctx, `
		SELECT reservation_id, menu_id, menu_name, price
		FROM reservation_items
		WHERE tenant_id = $1 AND reservation_id = ANY($2) AND deleted_at IS NULL
		ORDER BY created_at, id
	`, tenantID, pq.Array(resvIDs))
	if err != nil {
		return nil, err
	}
	defer rirows.Close()
	for rirows.Next() {
		var resvID string
		var item model.ReservedItem
		if err := rirows.Scan(&resvID, &item.MenuID, &item.Name, &item.Price); err != nil {
			return nil, err
		}
		resvItemMap[resvID] = append(resvItemMap[resvID], item)
	}
	if err := rirows.Err(); err != nil {
		return nil, err
	}

	for i, rec := range records {
		if rec.ReservationID != nil {
			reserved := resvItemMap[*rec.ReservationID]
			records[i].ReservedItems = reserved
			records[i].IsItemAdded, records[i].IsItemChanged = compareItems(reserved, rec.Items)
		}
	}
	return records, nil
}

type TreatmentRecordRepository interface {
	UpdateTreatmentRecord(ctx context.Context, tenantID, recordID string, input model.TreatmentRecordInput) (model.TreatmentRecord, error)
}

type postgresTreatmentRecordRepository struct {
	db *sql.DB
}

func NewTreatmentRecordRepository(db *sql.DB) TreatmentRecordRepository {
	return &postgresTreatmentRecordRepository{db: db}
}

// validateStaff checks that the staff member exists (and is not deleted) for the tenant.
func validateStaff(ctx context.Context, tx *sql.Tx, tenantID, staffID string) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM staff WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL)
	`, tenantID, staffID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrStaffNotFound
	}
	return nil
}

// validateMenuIDs checks that all referenced menu IDs exist for the tenant.
func validateMenuIDs(ctx context.Context, tx *sql.Tx, tenantID string, items []model.TreatmentRecordItemInput) error {
	menuIDSet := map[string]bool{}
	for _, item := range items {
		if item.MenuID != nil {
			menuIDSet[*item.MenuID] = true
		}
	}
	if len(menuIDSet) == 0 {
		return nil
	}
	uniqueMenuIDs := make([]string, 0, len(menuIDSet))
	for id := range menuIDSet {
		uniqueMenuIDs = append(uniqueMenuIDs, id)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM menus WHERE tenant_id = $1 AND id = ANY($2)
	`, tenantID, pq.Array(uniqueMenuIDs)).Scan(&count); err != nil {
		return err
	}
	if count != len(uniqueMenuIDs) {
		return ErrMenuNotFound
	}
	return nil
}

// insertRecordItems inserts items for a treatment record.
func insertRecordItems(ctx context.Context, tx *sql.Tx, tenantID, recordID string, items []model.TreatmentRecordItemInput) error {
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO treatment_record_items (tenant_id, treatment_record_id, menu_id, menu_name, price, duration_minutes, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp())
		`, tenantID, recordID, item.MenuID, item.Name, item.Price, item.DurationMinutes); err != nil {
			return err
		}
	}
	return nil
}

func (r *postgresTreatmentRecordRepository) UpdateTreatmentRecord(ctx context.Context, tenantID, recordID string, input model.TreatmentRecordInput) (model.TreatmentRecord, error) {
	var result model.TreatmentRecord
	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		var updatedAt string
		err := tx.QueryRowContext(ctx, `
			SELECT `+updatedAtSQL("tr")+`
			FROM treatment_records tr
			WHERE tr.tenant_id = $1 AND tr.id = $2 AND tr.deleted_at IS NULL
		`, tenantID, recordID).Scan(&updatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		if updatedAt != input.UpdatedAt {
			return ErrVersionConflict
		}

		if err := validateStaff(ctx, tx, tenantID, input.StaffID); err != nil {
			return err
		}
		if err := validateMenuIDs(ctx, tx, tenantID, input.Items); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE treatment_record_items
			SET deleted_at = now(), updated_at = now()
			WHERE tenant_id = $1 AND treatment_record_id = $2 AND deleted_at IS NULL
		`, tenantID, recordID); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE treatment_records
			SET staff_id = $3, total_price = $4, content = $5, note = $6, counseling_note = $7, updated_at = clock_timestamp()
			WHERE tenant_id = $1 AND id = $2
		`, tenantID, recordID, input.StaffID, input.TotalPrice, input.Content, input.Note, input.CounselingNote); err != nil {
			return err
		}

		// "Undo the visit" deletes this record, so a screen that was opened before this
		// change must not be able to do it.
		if _, err := tx.ExecContext(ctx, `
			UPDATE reservations r SET version = r.version + 1, updated_at = now()
			FROM treatment_records tr
			WHERE tr.tenant_id = $1 AND tr.id = $2 AND r.tenant_id = tr.tenant_id AND r.id = tr.reservation_id
		`, tenantID, recordID); err != nil {
			return err
		}

		if err := insertRecordItems(ctx, tx, tenantID, recordID, input.Items); err != nil {
			return err
		}

		var rerr error
		result, rerr = readOneRecord(ctx, tx, tenantID, recordID)
		return rerr
	})
	if err != nil {
		return model.TreatmentRecord{}, err
	}
	return result, nil
}
