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

// maxRecordBytes is enough for the longest texts (3 × 2000 chars) and 20 items.
const maxRecordBytes = 40 * 1024

const maxRecordItems = 20

var recordFields = []string{"staffId", "totalPrice", "content", "note", "counselingNote", "items", "updatedAt"}
var recordItemFields = []string{"menuId", "name", "price", "durationMinutes"}

type TreatmentRecordHandler struct {
	repo         repository.TreatmentRecordRepository
	maskContacts bool
}

func NewTreatmentRecordHandler(repo repository.TreatmentRecordRepository, maskContacts bool) *TreatmentRecordHandler {
	return &TreatmentRecordHandler{repo: repo, maskContacts: maskContacts}
}

func (h *TreatmentRecordHandler) UpdateTreatmentRecord(c *gin.Context) {
	recordID := c.Param("recordId")
	if !uuidRe.MatchString(recordID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	input, fields, err := validateTreatmentRecordRequest(c.Request)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}
	if len(fields) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fields})
		return
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	rec, err := h.repo.UpdateTreatmentRecord(ctx, tenant.ID, recordID, input)
	if err != nil {
		h.respondError(c, tenant.ID, err)
		return
	}
	if h.maskContacts {
		maskNote(rec.RequestNote)
	}
	c.JSON(http.StatusOK, gin.H{"record": rec})
}

func (h *TreatmentRecordHandler) respondError(c *gin.Context, tenantID string, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, repository.ErrVersionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "version conflict"})
	case errors.Is(err, repository.ErrStaffNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{"staffId"}})
	case errors.Is(err, repository.ErrMenuNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{"items"}})
	case errors.Is(err, repository.ErrBusy):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "busy"})
	default:
		log.Printf("UpdateTreatmentRecord tenant=%q: %s", tenantID, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

// parseTreatmentRecordContent parses the content fields shared between the update,
// complete, and draft endpoints. It returns field-level errors as a slice of names.
// counselingNote must always be sent, as "" when it is empty: a page that was opened before
// it existed does not send it, and would delete it, or complete a visit without its draft.
func parseTreatmentRecordContent(raw map[string]json.RawMessage) (model.TreatmentRecordContent, []string) {
	var content model.TreatmentRecordContent
	var fields []string
	var err error
	if content.StaffID, err = parseUUIDField(raw["staffId"]); err != nil {
		fields = append(fields, "staffId")
	}
	if raw["totalPrice"] != nil {
		if price, ok := parsePriceUpTo(raw["totalPrice"], maxRecordItems*maxPrice); ok {
			content.TotalPrice = &price
		} else {
			fields = append(fields, "totalPrice")
		}
	}
	var ok bool
	if content.Content, ok = parseRecordText(raw["content"]); !ok {
		fields = append(fields, "content")
	}
	if content.Note, ok = parseRecordText(raw["note"]); !ok {
		fields = append(fields, "note")
	}
	if raw["counselingNote"] == nil {
		fields = append(fields, "counselingNote")
	} else if content.CounselingNote, ok = parseRecordText(raw["counselingNote"]); !ok {
		fields = append(fields, "counselingNote")
	}
	if content.Items, ok = parseRecordItems(raw["items"]); !ok {
		fields = append(fields, "items")
	}
	return content, fields
}

// validateTreatmentRecordRequest returns the input, or the names of the fields
// that are wrong, or an error when the body as a whole cannot be read.
func validateTreatmentRecordRequest(r *http.Request) (model.TreatmentRecordInput, []string, error) {
	var input model.TreatmentRecordInput
	raw, err := readJSONBodyUpTo(r, recordFields, maxRecordBytes)
	if err != nil {
		return input, nil, err
	}

	content, fields := parseTreatmentRecordContent(raw)
	input.TreatmentRecordContent = content

	if raw["updatedAt"] == nil || json.Unmarshal(raw["updatedAt"], &input.UpdatedAt) != nil {
		fields = append(fields, "updatedAt")
	}
	return input, fields, nil
}

// parseRecordText allows line breaks and tabs: tabs come with text that is
// pasted from a table.
func parseRecordText(raw json.RawMessage) (*string, bool) {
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
	if utf8.RuneCountInString(s) > 2000 {
		return nil, false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return nil, false
		}
	}
	return &s, true
}

func parseRecordItems(raw json.RawMessage) ([]model.TreatmentRecordItemInput, bool) {
	var list []map[string]json.RawMessage
	if raw == nil || json.Unmarshal(raw, &list) != nil || len(list) > maxRecordItems {
		return nil, false
	}
	items := make([]model.TreatmentRecordItemInput, len(list))
	for i, obj := range list {
		var ok bool
		if items[i], ok = parseRecordItem(obj); !ok {
			return nil, false
		}
	}
	return items, true
}

func parseRecordItem(obj map[string]json.RawMessage) (model.TreatmentRecordItemInput, bool) {
	var item model.TreatmentRecordItemInput
	for k, v := range obj {
		if !slices.Contains(recordItemFields, k) {
			return item, false
		}
		if string(v) == "null" {
			delete(obj, k)
		}
	}

	var ok bool
	if item.Name, ok = parseMenuName(obj["name"]); !ok {
		return item, false
	}
	if item.Price, ok = parseMenuPrice(obj["price"]); !ok {
		return item, false
	}
	if obj["durationMinutes"] != nil {
		var minutes int
		if err := json.Unmarshal(obj["durationMinutes"], &minutes); err != nil || minutes < 1 || minutes > 600 {
			return item, false
		}
		item.DurationMinutes = &minutes
	}
	if obj["menuId"] != nil {
		menuID, err := parseUUIDField(obj["menuId"])
		if err != nil {
			return item, false
		}
		item.MenuID = &menuID
	}
	return item, true
}
