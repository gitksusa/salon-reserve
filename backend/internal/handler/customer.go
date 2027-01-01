package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/unicode/norm"

	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

var digitsRe = regexp.MustCompile(`^[0-9]+$`)

type CustomerHandler struct {
	repo         repository.CustomerRepository
	now          func() time.Time
	maskContacts bool
}

func NewCustomerHandler(repo repository.CustomerRepository, now func() time.Time, maskContacts bool) *CustomerHandler {
	return &CustomerHandler{repo: repo, now: now, maskContacts: maskContacts}
}

func (h *CustomerHandler) SearchCustomers(c *gin.Context) {
	raw, err := readJSONBody(c.Request, []string{"query", "page", "sort"})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}

	var fields []string
	var query string
	if raw["query"] != nil {
		err := json.Unmarshal(raw["query"], &query)
		query = strings.TrimSpace(query)
		if err != nil || utf8.RuneCountInString(query) > 50 || strings.ContainsFunc(query, unicode.IsControl) {
			fields = append(fields, "query")
		}
	}
	page := 1
	if raw["page"] != nil {
		if err := json.Unmarshal(raw["page"], &page); err != nil || page < 1 || page > 1000 {
			fields = append(fields, "page")
		}
	}
	sort := model.SortKana
	if raw["sort"] != nil {
		if err := json.Unmarshal(raw["sort"], &sort); err != nil || !slices.Contains(model.CustomerSorts, sort) {
			fields = append(fields, "sort")
		}
	}
	if len(fields) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fields})
		return
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	customers, hasNext, kanaRows, err := h.repo.SearchCustomers(c.Request.Context(), tenant.ID, h.newSearch(query, page, sort))
	if err != nil {
		log.Printf("SearchCustomers tenant=%q: %s", tenant.ID, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	if h.maskContacts {
		for i := range customers {
			maskInPlace(customers[i].Phone, nil)
		}
	}
	c.JSON(http.StatusOK, gin.H{"customers": customers, "hasNext": hasNext, "kanaRows": kanaRows})
}

// newSearch decides whether query is a phone number or a name. While phone
// numbers are hidden, a part of one finds nothing: otherwise the hidden digits
// could be found by trying them one by one.
func (h *CustomerHandler) newSearch(query string, page int, sort string) model.CustomerSearch {
	plain := norm.NFKC.String(query)
	if digits := phoneStripRe.ReplaceAllString(plain, ""); digitsRe.MatchString(digits) {
		return model.CustomerSearch{Phone: digits, ExactPhone: h.maskContacts, Page: page, Sort: sort}
	}
	name := strings.Join(strings.Fields(plain), "")
	return model.CustomerSearch{NameKana: normalizeKana(name), Name: name, Page: page, Sort: sort}
}

func (h *CustomerHandler) GetCustomer(c *gin.Context) {
	customerID := c.Param("customerId")
	if !uuidRe.MatchString(customerID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	detail, err := h.repo.GetCustomer(c.Request.Context(), tenant.ID, customerID, h.now())
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		log.Printf("GetCustomer tenant=%q: %s", tenant.ID, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	if h.maskContacts {
		maskCustomerDetail(&detail)
	}
	c.JSON(http.StatusOK, detail)
}

var customerEditFields = []string{
	"updatedAt", "lastNameKana", "firstNameKana", "name", "phone", "email", "counselingNote", "note",
}

func (h *CustomerHandler) UpdateCustomer(c *gin.Context) {
	customerID := c.Param("customerId")
	if !uuidRe.MatchString(customerID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	raw, err := readJSONBodyUpTo(c.Request, customerEditFields, maxRecordBytes)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": []string{}})
		return
	}

	var input model.CustomerInput
	var fields []string

	if raw["updatedAt"] == nil || json.Unmarshal(raw["updatedAt"], &input.UpdatedAt) != nil {
		fields = append(fields, "updatedAt")
	}

	lastKana, lastOK := parseNameKana(raw["lastNameKana"])
	if !lastOK {
		fields = append(fields, "lastNameKana")
	}
	firstKana, firstOK := parseNameKana(raw["firstNameKana"])
	if !firstOK {
		fields = append(fields, "firstNameKana")
	}
	if lastOK && firstOK {
		input.NameKana = lastKana + " " + firstKana
	}

	if raw["name"] != nil {
		var nameStr string
		if err := json.Unmarshal(raw["name"], &nameStr); err != nil {
			fields = append(fields, "name")
		} else {
			nameStr = normalizeNameSpaces(nameStr)
			if nameStr != "" {
				if strings.ContainsFunc(nameStr, unicode.IsControl) || utf8.RuneCountInString(nameStr) > 50 {
					fields = append(fields, "name")
				} else {
					input.Name = &nameStr
				}
			}
		}
	}

	if raw["phone"] != nil {
		input.UpdatePhone = true
		var phoneStr string
		if err := json.Unmarshal(raw["phone"], &phoneStr); err != nil {
			fields = append(fields, "phone")
		} else if phoneStr == "" {
			// clear phone
		} else {
			phone, err := parsePhone(raw["phone"])
			if err != nil {
				fields = append(fields, "phone")
			} else {
				input.Phone = &phone
			}
		}
	}

	if raw["email"] != nil {
		input.UpdateEmail = true
		var emailStr string
		if err := json.Unmarshal(raw["email"], &emailStr); err != nil {
			fields = append(fields, "email")
		} else if emailStr == "" {
			// clear email
		} else if strings.Contains(emailStr, "***") {
			fields = append(fields, "email")
		} else {
			email, err := parseEmail(raw["email"])
			if err != nil {
				fields = append(fields, "email")
			} else {
				input.Email = &email
			}
		}
	}

	var ok bool
	if input.CounselingNote, ok = parseRecordText(raw["counselingNote"]); !ok {
		fields = append(fields, "counselingNote")
	}
	if input.Note, ok = parseRecordText(raw["note"]); !ok {
		fields = append(fields, "note")
	}

	if len(fields) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fields})
		return
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	customer, samePhone, err := h.repo.UpdateCustomer(ctx, tenant.ID, customerID, input)
	if err != nil {
		h.respondCustomerError(c, tenant.ID, err)
		return
	}

	if h.maskContacts {
		maskInPlace(customer.Phone, customer.Email)
	}
	c.JSON(http.StatusOK, gin.H{"customer": customer, "samePhone": samePhone})
}

func (h *CustomerHandler) respondCustomerError(c *gin.Context, tenantID string, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, repository.ErrVersionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "version conflict"})
	case errors.Is(err, repository.ErrCustomerExists):
		c.JSON(http.StatusConflict, gin.H{"error": "customer exists"})
	case errors.Is(err, repository.ErrBusy):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "busy"})
	default:
		log.Printf("UpdateCustomer tenant=%q: %s", tenantID, repository.DescribeDBError(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

func maskCustomerDetail(d *model.CustomerDetail) {
	maskInPlace(d.Customer.Phone, d.Customer.Email)
	for i := range d.Upcoming {
		maskReservation(&d.Upcoming[i])
	}
	for i := range d.Records {
		maskNote(d.Records[i].RequestNote)
	}
}

// normalizeNameSpaces trims and collapses interior whitespace (including full-width) to a single space.
func normalizeNameSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
