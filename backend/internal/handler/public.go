package handler

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gitksusa/salon-reserve/backend/internal/booking"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

var jst = time.FixedZone("Asia/Tokyo", 9*60*60)

var uuidRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type PublicHandler struct {
	repo repository.PublicRepository
	now  func() time.Time
}

func NewPublicHandler(repo repository.PublicRepository, now func() time.Time) *PublicHandler {
	return &PublicHandler{repo: repo, now: now}
}

func (h *PublicHandler) GetTenant(c *gin.Context) {
	slug := c.Param("slug")
	tenant, err := h.repo.GetPublicTenant(c.Request.Context(), slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		log.Printf("GetTenant %q: %v", slug, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, tenant)
}

func (h *PublicHandler) GetAvailability(c *gin.Context) {
	slug := c.Param("slug")
	ctx := c.Request.Context()

	nowTime := h.now()
	nowJST := nowTime.In(jst)
	ty, tm, td := nowJST.Date()
	todayJST := time.Date(ty, tm, td, 0, 0, 0, 0, jst)

	// 1. Fetch tenant + booking settings (404 before param validation)
	settings, err := h.repo.GetAvailabilitySettings(ctx, slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		log.Printf("GetAvailabilitySettings %q: %v", slug, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	// 2. Validate menuId
	menuIDs := c.QueryArray("menuId")
	if len(menuIDs) == 0 || len(menuIDs) > 10 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	seen := make(map[string]struct{}, len(menuIDs))
	for _, id := range menuIDs {
		if !uuidRe.MatchString(id) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
			return
		}
		lower := strings.ToLower(id)
		if _, dup := seen[lower]; dup {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
			return
		}
		seen[lower] = struct{}{}
	}

	// 3. Validate from
	var fromDate time.Time
	if fromStr := c.Query("from"); fromStr != "" {
		parsed, perr := time.ParseInLocation("2006-01-02", fromStr, jst)
		if perr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
			return
		}
		if parsed.Before(todayJST) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
			return
		}
		if parsed.After(todayJST.AddDate(0, 0, 60)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
			return
		}
		fromDate = parsed
	} else {
		fromDate = todayJST
	}

	// 4. Fetch and validate menus
	menus, err := h.repo.GetMenusForAvailability(ctx, settings.TenantID, menuIDs)
	if err != nil {
		log.Printf("GetMenusForAvailability tenant=%q: %v", settings.TenantID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if len(menus) != len(menuIDs) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	totalMinutes := 0
	totalPrice := 0
	for _, m := range menus {
		totalMinutes += m.DurationMinutes
		totalPrice += m.Price
	}

	// 5. Fetch active staff
	staffIDs, err := h.repo.GetActiveStaffIDs(ctx, settings.TenantID)
	if err != nil {
		log.Printf("GetActiveStaffIDs tenant=%q: %v", settings.TenantID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	// 6. Fetch reservations in the 7-day window
	windowStart := fromDate
	windowEnd := fromDate.AddDate(0, 0, 7)
	resvs, err := h.repo.GetReservationsInWindow(ctx, settings.TenantID, windowStart, windowEnd)
	if err != nil {
		log.Printf("GetReservationsInWindow tenant=%q: %v", settings.TenantID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	// 7. Build busy map (active staff only)
	busyMap := make(map[string][]booking.Interval, len(staffIDs))
	for _, id := range staffIDs {
		busyMap[id] = nil
	}
	for _, r := range resvs {
		if _, ok := busyMap[r.StaffID]; ok {
			busyMap[r.StaffID] = append(busyMap[r.StaffID], booking.Interval{
				Start: r.StartAt,
				End:   r.EndAt,
			})
		}
	}

	// 8. Build table
	days := booking.BuildTable(booking.Params{
		Now:            nowTime,
		From:           fromDate,
		OpenMinutes:    settings.OpenMinutes,
		CloseMinutes:   settings.CloseMinutes,
		ClosedWeekdays: settings.ClosedWeekdays,
		CutoffHours:    settings.CutoffHours,
		TotalMinutes:   totalMinutes,
		Busy:           busyMap,
	})

	// Convert to response model
	respDays := make([]model.AvailDay, len(days))
	for i, d := range days {
		slots := make([]model.AvailSlot, len(d.Slots))
		for j, s := range d.Slots {
			slots[j] = model.AvailSlot{Time: s.Time, Status: string(s.Status)}
		}
		respDays[i] = model.AvailDay{
			Date:    d.Date,
			Weekday: d.Weekday,
			Slots:   slots,
		}
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, model.AvailabilityResponse{
		From:         fromDate.Format("2006-01-02"),
		TotalMinutes: totalMinutes,
		TotalPrice:   totalPrice,
		Days:         respDays,
	})
}
