package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

const dateLayout = "2006-01-02"

type AdminReservationHandler struct {
	repo         repository.AdminReservationRepository
	now          func() time.Time
	maskContacts bool
}

// NewAdminReservationHandler creates the handler. With maskContacts, phone numbers
// and email addresses are partly hidden, because everyone can log in to the demo.
func NewAdminReservationHandler(repo repository.AdminReservationRepository, now func() time.Time, maskContacts bool) *AdminReservationHandler {
	return &AdminReservationHandler{repo: repo, now: now, maskContacts: maskContacts}
}

func (h *AdminReservationHandler) applyMask(r *model.AdminReservation) {
	if h.maskContacts {
		maskReservation(r)
	}
}

func (h *AdminReservationHandler) ListReservationsByDate(c *gin.Context) {
	today := h.today()
	from := today
	if s, ok := c.GetQuery("from"); ok {
		var err error
		from, err = time.ParseInLocation(dateLayout, s, jst)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{"from"}})
			return
		}
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	list, err := h.repo.ListReservationsByDate(c.Request.Context(), tenant.ID, from)
	h.respondList(c, "ListReservationsByDate", list, err, gin.H{
		"today": today.Format(dateLayout), "from": from.Format(dateLayout),
	})
}

func (h *AdminReservationHandler) ListRecentReservations(c *gin.Context) {
	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	list, err := h.repo.ListRecentReservations(c.Request.Context(), tenant.ID)
	h.respondList(c, "ListRecentReservations", list, err, gin.H{"today": h.today().Format(dateLayout)})
}

// today returns 0:00 of the current day in Japan.
func (h *AdminReservationHandler) today() time.Time {
	y, m, d := h.now().In(jst).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, jst)
}

func (h *AdminReservationHandler) respondList(c *gin.Context, op string, list []model.AdminReservation, err error, body gin.H) {
	if err != nil {
		h.respondError(c, op, err)
		return
	}
	for i := range list {
		h.applyMask(&list[i])
	}
	body["reservations"] = list
	c.JSON(http.StatusOK, body)
}

var visitFields = []string{"version", "idempotencyKey", "staffId", "totalPrice", "content", "note", "counselingNote", "items"}

func (h *AdminReservationHandler) CompleteReservation(c *gin.Context) {
	h.saveVisit(c, "CompleteReservation", h.repo.CompleteReservation)
}

func (h *AdminReservationHandler) SaveDraft(c *gin.Context) {
	h.saveVisit(c, "SaveDraft", h.repo.SaveDraft)
}

func (h *AdminReservationHandler) ReopenReservation(c *gin.Context) {
	h.changeStatus(c, "ReopenReservation", h.repo.ReopenReservation)
}

// saveVisit reads what was done at a visit, and saves it with save.
func (h *AdminReservationHandler) saveVisit(
	c *gin.Context, op string,
	save func(ctx context.Context, tenantID, reservationID string, input model.VisitInput) (model.AdminReservation, error),
) {
	reservationID := c.Param("reservationId")
	if !uuidRe.MatchString(reservationID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	raw, err := readJSONBodyUpTo(c.Request, visitFields, maxRecordBytes)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}

	var input model.VisitInput
	var fields []string
	if raw["version"] == nil || json.Unmarshal(raw["version"], &input.Version) != nil || input.Version < 1 {
		fields = append(fields, "version")
	}
	if input.IdempotencyKey, err = parseUUIDField(raw["idempotencyKey"]); err != nil {
		fields = append(fields, "idempotencyKey")
	}
	content, contentFields := parseTreatmentRecordContent(raw)
	input.TreatmentRecordContent = content
	fields = append(fields, contentFields...)
	if len(fields) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fields})
		return
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	res, err := save(ctx, tenant.ID, reservationID, input)
	if err != nil {
		h.respondError(c, op, err)
		return
	}
	h.applyMask(&res)
	c.JSON(http.StatusOK, gin.H{"reservation": res})
}

func (h *AdminReservationHandler) changeStatus(
	c *gin.Context, op string,
	change func(ctx context.Context, tenantID, reservationID string, version int) (model.AdminReservation, error),
) {
	reservationID := c.Param("reservationId")
	if !uuidRe.MatchString(reservationID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	raw, err := readJSONBody(c.Request, []string{"version"})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}
	var version int
	if raw["version"] == nil || json.Unmarshal(raw["version"], &version) != nil || version < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{"version"}})
		return
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	res, err := change(ctx, tenant.ID, reservationID, version)
	if err != nil {
		h.respondError(c, op, err)
		return
	}
	h.applyMask(&res)
	c.JSON(http.StatusOK, gin.H{"reservation": res})
}

func (h *AdminReservationHandler) respondError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, repository.ErrVersionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "version conflict"})
	case errors.Is(err, repository.ErrInvalidStatus):
		c.JSON(http.StatusConflict, gin.H{"error": "invalid status"})
	case errors.Is(err, repository.ErrStaffNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{"staffId"}})
	case errors.Is(err, repository.ErrMenuNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{"items"}})
	case errors.Is(err, repository.ErrBusy):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "busy"})
	default:
		tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
		log.Printf("%s tenant=%q: %s", op, tenant.ID, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}
