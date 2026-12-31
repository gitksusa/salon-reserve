package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/unicode/norm"

	"github.com/gitksusa/salon-reserve/backend/internal/booking"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

var jst = time.FixedZone("Asia/Tokyo", 9*60*60)

var uuidRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// katakanaRe matches 1-30 full-width katakana characters including long vowel mark.
var katakanaRe = regexp.MustCompile(`^[ァ-ヶー]+$`)

// phoneStripRe matches characters to remove from phone numbers after NFKC.
// Removes: spaces (half/full), parentheses (half/full), and hyphen variants.
var phoneStripRe = regexp.MustCompile(`[\s　()（）\-‐‑‒–—―−ー]`)

// phoneRe validates normalized phone numbers.
var phoneRe = regexp.MustCompile(`^0[0-9]{9,10}$`)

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

	// 2. Validate menuId. A part that cannot be read would otherwise be dropped
	// silently, and the answer would be for something else.
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	menuIDs, err := normalizeMenuIDs(query["menuId"])
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	// 3. Validate from
	var fromDate time.Time
	if fromStr := query.Get("from"); fromStr != "" {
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

	// 4. Validate staffId (optional)
	nominatedStaffID, err := normalizeStaffID(query["staffId"])
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	// 5. Fetch and validate menus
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

	// 6. The staff whose free time counts: the nominated one, or everyone active
	staffIDs := []string{nominatedStaffID}
	if nominatedStaffID != "" {
		err := h.repo.CheckNominatedStaff(ctx, settings.TenantID, settings.IsStaffSelectionEnabled, nominatedStaffID)
		if errors.Is(err, repository.ErrStaffUnavailable) {
			c.JSON(http.StatusConflict, gin.H{"error": "staff unavailable"})
			return
		}
		if err != nil {
			log.Printf("CheckNominatedStaff tenant=%q: %v", settings.TenantID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
	} else {
		staffIDs, err = h.repo.GetActiveStaffIDs(ctx, settings.TenantID)
		if err != nil {
			log.Printf("GetActiveStaffIDs tenant=%q: %v", settings.TenantID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
	}

	// 7. Fetch reservations in the 7-day window
	windowStart := fromDate
	windowEnd := fromDate.AddDate(0, 0, 7)
	resvs, err := h.repo.GetReservationsInWindow(ctx, settings.TenantID, windowStart, windowEnd)
	if err != nil {
		log.Printf("GetReservationsInWindow tenant=%q: %v", settings.TenantID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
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
		Busy:           booking.BusyByStaff(staffIDs, resvs),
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

// ---------- CreateReservation ----------

var reservationFields = []string{
	"menuIds", "staffId", "date", "time",
	"totalMinutes", "totalPrice",
	"lastNameKana", "firstNameKana",
	"phone", "email",
	"contactMethod", "visitType",
	"requestNote", "idempotencyKey",
}

func (h *PublicHandler) CreateReservation(c *gin.Context) {
	slug := c.Param("slug")
	// The limit covers everything, including waiting for a database connection
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	// All responses must have Cache-Control: no-store
	c.Header("Cache-Control", "no-store")

	// Step 1: 404 check before input validation
	settings, err := h.repo.GetAvailabilitySettings(ctx, slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "busy"})
			return
		}
		log.Printf("CreateReservation tenant=%q: %s", slug, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	// Step 2: validate input
	validated, fieldErrs, structErr := validateReservationRequest(c.Request)
	if structErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}
	if len(fieldErrs) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fieldErrs})
		return
	}

	input := model.CreateReservationInput{
		TenantID:         settings.TenantID,
		MenuIDs:          validated.MenuIDs,
		NominatedStaffID: validated.NominatedStaffID,
		StartAt:          validated.StartAt,
		TotalMinutes:     validated.TotalMinutes,
		TotalPrice:       validated.TotalPrice,
		NameKana:         validated.NameKana,
		Phone:            validated.Phone,
		Email:            validated.Email,
		ContactMethod:    validated.ContactMethod,
		VisitType:        validated.VisitType,
		RequestNote:      validated.RequestNote,
		IdempotencyKey:   validated.IdempotencyKey,
	}

	info, isNew, err := h.repo.CreateReservation(ctx, input, h.now)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		case errors.Is(err, repository.ErrMenuChanged):
			c.JSON(http.StatusConflict, gin.H{"error": "menu changed"})
		case errors.Is(err, repository.ErrSlotUnavailable):
			c.JSON(http.StatusConflict, gin.H{"error": "slot unavailable"})
		case errors.Is(err, repository.ErrStaffUnavailable):
			c.JSON(http.StatusConflict, gin.H{"error": "staff unavailable"})
		case errors.Is(err, repository.ErrPhoneOnly):
			c.JSON(http.StatusConflict, gin.H{"error": "phone only"})
		case errors.Is(err, repository.ErrLimitReached):
			c.JSON(http.StatusConflict, gin.H{"error": "limit reached"})
		case errors.Is(err, repository.ErrBusy):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "busy"})
		default:
			log.Printf("CreateReservation tenant=%q: %s", slug, repository.DescribeDBError(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		}
		return
	}

	status := http.StatusCreated
	if !isNew {
		status = http.StatusOK
	}
	c.JSON(status, gin.H{"reservation": info})
}

// validatedReservation holds the parse+normalize results.
type validatedReservation struct {
	MenuIDs          []string
	NominatedStaffID string // empty means no nomination
	StartAt          time.Time
	TotalMinutes     int
	TotalPrice       int
	NameKana         string
	Phone            string
	Email            string
	ContactMethod    string
	VisitType        string
	RequestNote      *string
	IdempotencyKey   string
}

// validateReservationRequest parses and validates the request body.
// Returns (result, nil, nil) on success.
// Returns (nil, fieldErrors, nil) on field validation failure.
// Returns (nil, nil, err) on structural error (bad JSON, unknown field, etc.).
func validateReservationRequest(r *http.Request) (*validatedReservation, []string, error) {
	raw, err := readJSONBody(r, reservationFields)
	if err != nil {
		return nil, nil, err
	}

	var fields []string
	res := &validatedReservation{}

	// menuIds
	if menuIDs, err := parseMenuIDs(raw["menuIds"]); err != nil {
		fields = append(fields, "menuIds")
	} else {
		res.MenuIDs = menuIDs
	}

	// staffId: missing or null means no nomination
	if raw["staffId"] != nil {
		staffID, staffErr := parseUUIDField(raw["staffId"])
		if staffErr != nil {
			fields = append(fields, "staffId")
		}
		res.NominatedStaffID = staffID
	}

	// date + time → StartAt
	date, dateErr := parseLayout(raw["date"], "2006-01-02")
	if dateErr != nil {
		fields = append(fields, "date")
	}
	clock, timeErr := parseLayout(raw["time"], "15:04")
	if timeErr != nil {
		fields = append(fields, "time")
	}
	if dateErr == nil && timeErr == nil {
		res.StartAt = time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), 0, 0, jst)
	}

	// totalMinutes
	if v, err := parseNonNegInt(raw["totalMinutes"]); err != nil {
		fields = append(fields, "totalMinutes")
	} else {
		res.TotalMinutes = v
	}

	// totalPrice
	if v, err := parseNonNegInt(raw["totalPrice"]); err != nil {
		fields = append(fields, "totalPrice")
	} else {
		res.TotalPrice = v
	}

	// lastNameKana + firstNameKana → NameKana
	lastKana, lastOK := parseNameKana(raw["lastNameKana"])
	if !lastOK {
		fields = append(fields, "lastNameKana")
	}
	firstKana, firstOK := parseNameKana(raw["firstNameKana"])
	if !firstOK {
		fields = append(fields, "firstNameKana")
	}
	if lastOK && firstOK {
		res.NameKana = lastKana + " " + firstKana
	}

	// phone
	if phone, err := parsePhone(raw["phone"]); err != nil {
		fields = append(fields, "phone")
	} else {
		res.Phone = phone
	}

	// email
	if email, err := parseEmail(raw["email"]); err != nil {
		fields = append(fields, "email")
	} else {
		res.Email = email
	}

	// contactMethod
	if cm, err := parseEnum(raw["contactMethod"], "email", "phone"); err != nil {
		fields = append(fields, "contactMethod")
	} else {
		res.ContactMethod = cm
	}

	// visitType
	if vt, err := parseEnum(raw["visitType"], "first", "repeat"); err != nil {
		fields = append(fields, "visitType")
	} else {
		res.VisitType = vt
	}

	// requestNote (optional)
	if note, err := parseRequestNote(raw["requestNote"]); err != nil {
		fields = append(fields, "requestNote")
	} else {
		res.RequestNote = note
	}

	// idempotencyKey
	if key, err := parseUUIDField(raw["idempotencyKey"]); err != nil {
		fields = append(fields, "idempotencyKey")
	} else {
		res.IdempotencyKey = key
	}

	if len(fields) > 0 {
		return nil, fields, nil
	}
	return res, nil, nil
}

// ---------- field parsers ----------

func parseMenuIDs(raw json.RawMessage) ([]string, error) {
	if raw == nil {
		return nil, errors.New("missing")
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		return nil, err
	}
	return normalizeMenuIDs(ids)
}

// normalizeMenuIDs checks for 1 to 10 different UUIDs and returns them in lower case.
func normalizeMenuIDs(ids []string) ([]string, error) {
	if len(ids) < 1 || len(ids) > 10 {
		return nil, errors.New("out of range")
	}
	seen := make(map[string]bool, len(ids))
	out := make([]string, len(ids))
	for i, id := range ids {
		if !uuidRe.MatchString(id) {
			return nil, errors.New("not uuid")
		}
		out[i] = strings.ToLower(id)
		if seen[out[i]] {
			return nil, errors.New("duplicate")
		}
		seen[out[i]] = true
	}
	return out, nil
}

// normalizeStaffID reads the optional query parameter. An empty result means no nomination.
func normalizeStaffID(values []string) (string, error) {
	if len(values) == 0 || (len(values) == 1 && values[0] == "") {
		return "", nil
	}
	if len(values) > 1 || !uuidRe.MatchString(values[0]) {
		return "", errors.New("invalid staff id")
	}
	return strings.ToLower(values[0]), nil
}

// parseLayout parses a string that must match the layout exactly ("9:00" is not "15:04").
func parseLayout(raw json.RawMessage, layout string) (time.Time, error) {
	if raw == nil {
		return time.Time{}, errors.New("missing")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return time.Time{}, err
	}
	t, err := time.ParseInLocation(layout, s, jst)
	if err != nil {
		return time.Time{}, err
	}
	if t.Format(layout) != s {
		return time.Time{}, errors.New("not in the expected form")
	}
	return t, nil
}

func parseNonNegInt(raw json.RawMessage) (int, error) {
	if raw == nil {
		return 0, errors.New("missing")
	}
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, err
	}
	if v < 0 {
		return 0, errors.New("negative")
	}
	return v, nil
}

func normalizeKana(s string) string {
	s = norm.NFKC.String(s)
	runes := []rune(s)
	for i, r := range runes {
		if r >= 'ぁ' && r <= 'ゖ' {
			runes[i] = r + 0x60
		}
	}
	return string(runes)
}

func parseNameKana(raw json.RawMessage) (string, bool) {
	if raw == nil {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	s = strings.TrimSpace(s)
	s = normalizeKana(s)
	if !katakanaRe.MatchString(s) {
		return "", false
	}
	if utf8.RuneCountInString(s) > 30 {
		return "", false
	}
	return s, true
}

func parsePhone(raw json.RawMessage) (string, error) {
	if raw == nil {
		return "", errors.New("missing")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	s = norm.NFKC.String(s)
	s = phoneStripRe.ReplaceAllString(s, "")
	if !phoneRe.MatchString(s) {
		return "", errors.New("invalid phone")
	}
	return s, nil
}

func parseEmail(raw json.RawMessage) (string, error) {
	if raw == nil {
		return "", errors.New("missing")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	s = strings.TrimSpace(s)
	if len(s) > 254 {
		return "", errors.New("too long")
	}
	addr, err := mail.ParseAddress(s)
	if err != nil {
		return "", err
	}
	if addr.Name != "" {
		return "", errors.New("has display name")
	}
	if addr.Address != s {
		return "", errors.New("address mismatch")
	}
	at := strings.LastIndex(s, "@")
	if at < 0 {
		return "", errors.New("no @")
	}
	domain := s[at+1:]
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, "[") {
		return "", errors.New("no dot in domain")
	}
	return s, nil
}

func parseEnum(raw json.RawMessage, allowed ...string) (string, error) {
	if raw == nil {
		return "", errors.New("missing")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	for _, a := range allowed {
		if s == a {
			return s, nil
		}
	}
	return "", errors.New("not in enum")
}

func parseRequestNote(raw json.RawMessage) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return nil, errors.New("invalid control char")
		}
	}
	if utf8.RuneCountInString(s) > 500 {
		return nil, errors.New("too long")
	}
	return &s, nil
}

func parseUUIDField(raw json.RawMessage) (string, error) {
	if raw == nil {
		return "", errors.New("missing")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	if !uuidRe.MatchString(s) {
		return "", errors.New("not uuid")
	}
	return strings.ToLower(s), nil
}
