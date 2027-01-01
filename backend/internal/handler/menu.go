package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

var (
	menuFields     = []string{"name", "description", "price", "durationMinutes", "isActive"}
	menuEditFields = append([]string{"updatedAt"}, menuFields...)
)

// maxPrice is the limit for one menu or one item.
const maxPrice = 1_000_000

type MenuHandler struct {
	repo repository.MenuRepository
}

func NewMenuHandler(repo repository.MenuRepository) *MenuHandler {
	return &MenuHandler{repo: repo}
}

func (h *MenuHandler) ListMenus(c *gin.Context) {
	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)

	menus, err := h.repo.ListMenus(c.Request.Context(), tenant.ID)
	if err != nil {
		log.Printf("ListMenus tenant=%q: %s", tenant.ID, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"menus": menus})
}

func (h *MenuHandler) CreateMenu(c *gin.Context) {
	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	input, fieldErrs, structErr := validateMenuRequest(c.Request, menuFields)
	if structErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}
	if len(fieldErrs) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fieldErrs})
		return
	}

	menu, err := h.repo.CreateMenu(ctx, tenant.ID, *input)
	if err != nil {
		h.handleMenuErr(c, tenant.ID, "CreateMenu", err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"menu": menu})
}

func (h *MenuHandler) UpdateMenu(c *gin.Context) {
	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	menuID := c.Param("menuId")
	if !uuidRe.MatchString(menuID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	menuID = strings.ToLower(menuID)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	input, fieldErrs, structErr := validateMenuRequest(c.Request, menuEditFields)
	if structErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}
	if len(fieldErrs) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fieldErrs})
		return
	}

	menu, err := h.repo.UpdateMenu(ctx, tenant.ID, menuID, *input)
	if err != nil {
		h.handleMenuErr(c, tenant.ID, "UpdateMenu", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"menu": menu})
}

func (h *MenuHandler) handleMenuErr(c *gin.Context, tenantID, op string, err error) {
	switch {
	case errors.Is(err, repository.ErrTooManyMenus):
		c.JSON(http.StatusConflict, gin.H{"error": "too many menus"})
	case errors.Is(err, repository.ErrVersionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "version conflict"})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, repository.ErrBusy):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "busy"})
	default:
		log.Printf("%s tenant=%q: %s", op, tenantID, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

// validateMenuRequest parses and validates the menu request body. allowed is
// menuFields, or menuEditFields for an update, which also needs "updatedAt".
// Returns (input, nil, nil) on success.
// Returns (nil, fieldErrors, nil) on field validation failure.
// Returns (nil, nil, err) on structural error.
func validateMenuRequest(r *http.Request, allowed []string) (*model.MenuInput, []string, error) {
	raw, err := readJSONBody(r, allowed)
	if err != nil {
		return nil, nil, err
	}

	var fields []string
	input := &model.MenuInput{}

	if slices.Contains(allowed, "updatedAt") {
		if raw["updatedAt"] == nil || json.Unmarshal(raw["updatedAt"], &input.UpdatedAt) != nil {
			fields = append(fields, "updatedAt")
		}
	}

	if name, ok := parseMenuName(raw["name"]); ok {
		input.Name = name
	} else {
		fields = append(fields, "name")
	}

	if desc, ok := parseMenuDescription(raw["description"]); ok {
		input.Description = desc
	} else {
		fields = append(fields, "description")
	}

	if price, ok := parseMenuPrice(raw["price"]); ok {
		input.Price = price
	} else {
		fields = append(fields, "price")
	}

	if dur, ok := parseMenuDuration(raw["durationMinutes"]); ok {
		input.DurationMinutes = dur
	} else {
		fields = append(fields, "durationMinutes")
	}

	if active, ok := parseMenuIsActive(raw["isActive"]); ok {
		input.IsActive = active
	} else {
		fields = append(fields, "isActive")
	}

	if len(fields) > 0 {
		return nil, fields, nil
	}
	return input, nil, nil
}

func parseMenuName(raw json.RawMessage) (string, bool) {
	if raw == nil {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < 1 || n > 50 {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return s, true
}

func parseMenuDescription(raw json.RawMessage) (*string, bool) {
	if raw == nil {
		return nil, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, false
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	if utf8.RuneCountInString(s) > 200 {
		return nil, false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' {
			return nil, false
		}
	}
	return &s, true
}

func parseMenuPrice(raw json.RawMessage) (int, bool) {
	return parsePriceUpTo(raw, maxPrice)
}

func parsePriceUpTo(raw json.RawMessage, limit int) (int, bool) {
	if raw == nil {
		return 0, false
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	if n < 0 || n > limit {
		return 0, false
	}
	return n, true
}

func parseMenuDuration(raw json.RawMessage) (int, bool) {
	if raw == nil {
		return 0, false
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	if n < 5 || n > 600 || n%5 != 0 {
		return 0, false
	}
	return n, true
}

func parseMenuIsActive(raw json.RawMessage) (bool, bool) {
	if raw == nil {
		return false, false
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, false
	}
	return b, true
}
