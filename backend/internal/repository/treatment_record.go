package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

// recordUpdatedAt is the time of the last change, exact enough to notice every change.
const recordUpdatedAt = `to_char(tr.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`

type TreatmentRecordRepository interface {
	UpdateTreatmentRecord(ctx context.Context, tenantID, recordID string, input model.TreatmentRecordInput) (model.TreatmentRecord, error)
}

type postgresTreatmentRecordRepository struct {
	db *sql.DB
}

func NewTreatmentRecordRepository(db *sql.DB) TreatmentRecordRepository {
	return &postgresTreatmentRecordRepository{db: db}
}

func (r *postgresTreatmentRecordRepository) UpdateTreatmentRecord(ctx context.Context, tenantID, recordID string, input model.TreatmentRecordInput) (model.TreatmentRecord, error) {
	var result model.TreatmentRecord
	err := withTenantLock(ctx, r.db, tenantID, func(tx *sql.Tx) error {
		var updatedAt string
		err := tx.QueryRowContext(ctx, `
			SELECT `+recordUpdatedAt+`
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

		var staffExists bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS(SELECT 1 FROM staff WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL)
		`, tenantID, input.StaffID).Scan(&staffExists); err != nil {
			return err
		}
		if !staffExists {
			return ErrStaffNotFound
		}

		menuIDSet := map[string]bool{}
		for _, item := range input.Items {
			if item.MenuID != nil {
				menuIDSet[*item.MenuID] = true
			}
		}
		uniqueMenuIDs := make([]string, 0, len(menuIDSet))
		for id := range menuIDSet {
			uniqueMenuIDs = append(uniqueMenuIDs, id)
		}
		if len(uniqueMenuIDs) > 0 {
			var count int
			if err := tx.QueryRowContext(ctx, `
				SELECT count(*) FROM menus
				WHERE tenant_id = $1 AND id = ANY($2)
			`, tenantID, pq.Array(uniqueMenuIDs)).Scan(&count); err != nil {
				return err
			}
			if count != len(uniqueMenuIDs) {
				return ErrMenuNotFound
			}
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
			SET staff_id = $3, total_price = $4, content = $5, note = $6, updated_at = clock_timestamp()
			WHERE tenant_id = $1 AND id = $2
		`, tenantID, recordID, input.StaffID, input.TotalPrice, input.Content, input.Note); err != nil {
			return err
		}

		for _, item := range input.Items {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO treatment_record_items (tenant_id, treatment_record_id, menu_id, menu_name, price, duration_minutes, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp())
			`, tenantID, recordID, item.MenuID, item.Name, item.Price, item.DurationMinutes); err != nil {
				return err
			}
		}

		err = tx.QueryRowContext(ctx, `
			SELECT tr.id, to_char(tr.visited_on, 'YYYY-MM-DD'), tr.staff_id, s.name, tr.total_price,
				tr.content, tr.note, r.request_note, tr.reservation_id, `+recordUpdatedAt+`
			FROM treatment_records tr
			JOIN staff s ON s.tenant_id = tr.tenant_id AND s.id = tr.staff_id
			LEFT JOIN reservations r ON r.tenant_id = tr.tenant_id AND r.id = tr.reservation_id
			WHERE tr.tenant_id = $1 AND tr.id = $2
		`, tenantID, recordID).Scan(
			&result.ID, &result.VisitedOn, &result.StaffID, &result.StaffName, &result.TotalPrice,
			&result.Content, &result.Note, &result.RequestNote, &result.ReservationID, &result.UpdatedAt,
		)
		if err != nil {
			return err
		}
		result.Items = []model.TreatmentRecordItem{}

		irows, err := tx.QueryContext(ctx, `
			SELECT menu_id, menu_name, price, duration_minutes
			FROM treatment_record_items
			WHERE tenant_id = $1 AND treatment_record_id = $2 AND deleted_at IS NULL
			ORDER BY created_at, id
		`, tenantID, recordID)
		if err != nil {
			return err
		}
		defer irows.Close()
		for irows.Next() {
			var item model.TreatmentRecordItem
			if err := irows.Scan(&item.MenuID, &item.Name, &item.Price, &item.DurationMinutes); err != nil {
				return err
			}
			result.Items = append(result.Items, item)
		}
		return irows.Err()
	})
	if err != nil {
		return model.TreatmentRecord{}, err
	}
	return result, nil
}
