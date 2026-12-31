package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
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
	raw, err := readJSONBody(c.Request, []string{"query", "page"})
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
	if len(fields) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "fields": fields})
		return
	}

	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)
	customers, hasNext, err := h.repo.SearchCustomers(c.Request.Context(), tenant.ID, h.newSearch(query, page))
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
	c.JSON(http.StatusOK, gin.H{"customers": customers, "hasNext": hasNext})
}

// newSearch decides whether query is a phone number or a name. While phone
// numbers are hidden, a part of one finds nothing: otherwise the hidden digits
// could be found by trying them one by one.
func (h *CustomerHandler) newSearch(query string, page int) model.CustomerSearch {
	plain := norm.NFKC.String(query)
	if digits := phoneStripRe.ReplaceAllString(plain, ""); digitsRe.MatchString(digits) {
		return model.CustomerSearch{Phone: digits, ExactPhone: h.maskContacts, Page: page}
	}
	name := strings.Join(strings.Fields(plain), "")
	return model.CustomerSearch{NameKana: normalizeKana(name), Name: name, Page: page}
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
		maskInPlace(detail.Customer.Phone, detail.Customer.Email)
		for i := range detail.Upcoming {
			maskReservation(&detail.Upcoming[i])
		}
		for _, r := range detail.Records {
			maskNote(r.RequestNote)
		}
	}
	c.JSON(http.StatusOK, detail)
}
