package handler_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gitksusa/salon-reserve/backend/internal/handler"
	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

// ---------- helpers ----------

func insertFullCustomer(t *testing.T, db *sql.DB, tenantID, nameKana string, name, phone, email *string) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO customers (tenant_id, name_kana, name, phone_number, email) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		tenantID, nameKana, name, phone, email,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func insertTreatmentRecord(t *testing.T, db *sql.DB, tenantID, customerID, staffID string, reservationID *string, visitedOn string, totalPrice *int) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO treatment_records (tenant_id, customer_id, staff_id, reservation_id, visited_on, total_price) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		tenantID, customerID, staffID, reservationID, visitedOn, totalPrice,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func insertTreatmentRecordItem(t *testing.T, db *sql.DB, tenantID, recordID string, menuID *string, name string, price int, durationMinutes *int) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO treatment_record_items (tenant_id, treatment_record_id, menu_id, menu_name, price, duration_minutes) VALUES ($1, $2, $3, $4, $5, $6)`,
		tenantID, recordID, menuID, name, price, durationMinutes,
	)
	require.NoError(t, err)
}

func newCustomerRouter(t *testing.T, e *adminResvEnv, now time.Time, maskContacts bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cH := handler.NewCustomerHandler(repository.NewCustomerRepository(e.db), func() time.Time { return now }, maskContacts)
	trH := handler.NewTreatmentRecordHandler(repository.NewTreatmentRecordRepository(e.db), maskContacts)
	r := gin.New()
	admin := r.Group("/api/admin/tenants/:slug",
		middleware.RequireAuth(repository.NewUserRepository(e.db), testJWTKey),
		middleware.RequireTenant(repository.NewTenantRepository(e.db)))
	admin.POST("/customers/search", cH.SearchCustomers)
	admin.GET("/customers/:customerId", cH.GetCustomer)
	admin.PUT("/customers/:customerId", cH.UpdateCustomer)
	admin.PUT("/treatment-records/:recordId", trH.UpdateTreatmentRecord)
	return r
}

func doUpdateCustomer(t *testing.T, r *gin.Engine, slug, token, customerID string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return doMenuRequest(t, r, http.MethodPut, "/api/admin/tenants/"+slug+"/customers/"+customerID, token, body)
}

type updateCustomerResp struct {
	Customer  model.CustomerInfo        `json:"customer"`
	SamePhone []model.CustomerSamePhone `json:"samePhone"`
}

func decodeUpdateCustomer(t *testing.T, w *httptest.ResponseRecorder) updateCustomerResp {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp updateCustomerResp
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp
}

func customerUpdatedAt(t *testing.T, db interface{ QueryRow(string, ...any) *sql.Row }, customerID string) string {
	t.Helper()
	var at time.Time
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM customers WHERE id = $1`, customerID).Scan(&at))
	return at.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func doSearch(t *testing.T, r *gin.Engine, slug, token string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return doMenuRequest(t, r, http.MethodPost, "/api/admin/tenants/"+slug+"/customers/search", token, body)
}

func doGetCustomer(t *testing.T, r *gin.Engine, slug, token, customerID string) *httptest.ResponseRecorder {
	t.Helper()
	return doMenuRequest(t, r, http.MethodGet, "/api/admin/tenants/"+slug+"/customers/"+customerID, token, nil)
}

type searchResp struct {
	Customers []model.CustomerSummary `json:"customers"`
	HasNext   bool                    `json:"hasNext"`
	KanaRows  []model.KanaRow         `json:"kanaRows"`
}

func decodeSearch(t *testing.T, w *httptest.ResponseRecorder) searchResp {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp searchResp
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp
}

func decodeCustomer(t *testing.T, w *httptest.ResponseRecorder) model.CustomerDetail {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var detail model.CustomerDetail
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detail))
	return detail
}

func sp(s string) *string { return &s }
func ip(i int) *int       { return &i }

// ---------- test 1: 全員の一覧 ----------

func TestCustomerSearch_AllList(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	ids := make([]string, 51)
	for i := range 51 {
		ids[i] = insertFullCustomer(t, e.db, e.tenantID, fmt.Sprintf("ア%02d テスト", i), nil, nil, nil)
	}
	deleted := insertFullCustomer(t, e.db, e.tenantID, "デリート テスト", nil, nil, nil)
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id = $1`, deleted)
	other := newAdminResvShop(t, e.db, "srch-other")
	insertFullCustomer(t, e.db, other.tenantID, "タナカ タロウ", nil, nil, nil)

	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{}))
	assert.True(t, resp.HasNext)
	assert.Len(t, resp.Customers, 50)
	for i := range 50 {
		assert.Equal(t, ids[i], resp.Customers[i].ID, "page1 index %d", i)
	}

	resp2 := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"page": 2}))
	assert.False(t, resp2.HasNext)
	assert.Len(t, resp2.Customers, 2)
	assert.Equal(t, ids[50], resp2.Customers[0].ID)
	assert.Equal(t, e.customerID, resp2.Customers[1].ID)

	// exactly one page
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id IN ($1, $2)`, ids[50], e.customerID)
	resp = decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{}))
	assert.False(t, resp.HasNext)
	assert.Len(t, resp.Customers, 50)
}

// ---------- test 2: カナ検索 ----------

func TestCustomerSearch_Kana(t *testing.T) {
	e := newAdminResvEnv(t)
	yamadaID := insertFullCustomer(t, e.db, e.tenantID, "ヤマダ ハナコ", nil, nil, nil)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	for _, query := range []string{"やまだ", "ﾔﾏﾀﾞ", "ヤマダハナコ"} {
		resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": query}))
		require.Len(t, resp.Customers, 1, "query=%q", query)
		assert.Equal(t, yamadaID, resp.Customers[0].ID, "query=%q", query)
	}

	// the name in kanji, with hiragana and a full-width space
	satoID := insertFullCustomer(t, e.db, e.tenantID, "サトウ サクラ", sp("佐藤　さくら"), nil, nil)
	for _, query := range []string{"佐藤", "佐藤さくら", "佐藤 さくら", "さくら"} {
		resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": query}))
		require.Len(t, resp.Customers, 1, "query=%q", query)
		assert.Equal(t, satoID, resp.Customers[0].ID, "query=%q", query)
	}

	// full-width letters are found in both forms
	aID := insertFullCustomer(t, e.db, e.tenantID, "ヤマモト エイコ", sp("山本Ａ子"), nil, nil)
	for _, query := range []string{"山本Ａ子", "山本A子"} {
		resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": query}))
		require.Len(t, resp.Customers, 1, "query=%q", query)
		assert.Equal(t, aID, resp.Customers[0].ID, "query=%q", query)
	}

	for _, query := range []string{"%", "_", `\`} {
		resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": query}))
		assert.Empty(t, resp.Customers, "query=%q should return 0", query)
	}
}

func TestCustomerSearch_Invalid(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	long := strings.Repeat("ア", 50)

	for _, body := range []map[string]any{{"query": " " + long + " "}, {"page": 1000}, {"query": nil, "page": nil}, {"query": "  "}} {
		decodeSearch(t, doSearch(t, r, "shop", e.token, body))
	}
	for _, tc := range []struct {
		body   map[string]any
		fields string
	}{
		{map[string]any{"query": long + "ア"}, `["query"]`},
		{map[string]any{"query": 1}, `["query"]`},
		{map[string]any{"query": "a\x00b"}, `["query"]`},
		{map[string]any{"page": 0}, `["page"]`},
		{map[string]any{"page": 1001}, `["page"]`},
		{map[string]any{"page": 1.5}, `["page"]`},
		{map[string]any{"page": "1"}, `["page"]`},
		{map[string]any{"query": long + "ア", "page": 0}, `["query","page"]`},
		{map[string]any{"name": "x"}, `[]`},
	} {
		w := doSearch(t, r, "shop", e.token, tc.body)
		assert.Equal(t, http.StatusBadRequest, w.Code, tc.body)
		assert.JSONEq(t, `{"error":"invalid request","fields":`+tc.fields+`}`, w.Body.String(), tc.body)
	}
}

// ---------- test 3: 電話番号検索 ----------

func TestCustomerSearch_Phone(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	rMask := newCustomerRouter(t, e, jan(5, 9, 0), true)

	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": "09012345678"}))
	require.Len(t, resp.Customers, 1)
	assert.Equal(t, e.customerID, resp.Customers[0].ID)

	resp = decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": "090-1234-5678"}))
	require.Len(t, resp.Customers, 1)
	assert.Equal(t, e.customerID, resp.Customers[0].ID)

	// partial match works in non-demo mode
	resp = decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": "0901234"}))
	require.Len(t, resp.Customers, 1)
	assert.Equal(t, e.customerID, resp.Customers[0].ID)

	// While phone numbers are hidden, only all digits find the customer
	for _, query := range []string{"0901234", "5678", "0901234567", "090123456789"} {
		assert.Empty(t, decodeSearch(t, doSearch(t, rMask, "shop", e.token, map[string]any{"query": query})).Customers, query)
	}
	w := doSearch(t, rMask, "shop", e.token, map[string]any{"query": "０９０ー１２３４ー５６７８"})
	resp = decodeSearch(t, w)
	require.Len(t, resp.Customers, 1)
	assert.Equal(t, "090******78", *resp.Customers[0].Phone)
	assert.NotContains(t, w.Body.String(), "09012345678")
}

// ---------- test 4: visitCount と lastVisitedOn ----------

func TestCustomerSearch_VisitStats(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-05", nil)
	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-10", nil)
	deletedRec := insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-20", nil)
	e.exec(t, `UPDATE treatment_records SET deleted_at = now() WHERE id = $1`, deletedRec)

	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": "テスト"}))
	require.Len(t, resp.Customers, 1)
	c := resp.Customers[0]
	assert.Equal(t, 2, c.VisitCount)
	require.NotNil(t, c.LastVisitedOn)
	assert.Equal(t, "2027-01-10", *c.LastVisitedOn)

	insertFullCustomer(t, e.db, e.tenantID, "キロク ナシ", nil, nil, nil)
	resp = decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": "キロク"}))
	require.Len(t, resp.Customers, 1)
	assert.Nil(t, resp.Customers[0].LastVisitedOn)
	assert.Equal(t, 0, resp.Customers[0].VisitCount)
}

// ---------- test 5: 1人分の全項目 ----------

func TestCustomerGet_AllFields(t *testing.T) {
	e := newAdminResvEnv(t)
	e.exec(t, `UPDATE customers SET name = '山田 花子', counseling_note = '問診', note = 'メモ' WHERE id = $1`, e.customerID)

	laterID := e.book(t, jan(6, 10, 0))
	futureID := e.book(t, jan(5, 10, 0))
	e.addItem(t, futureID, "メニュー", 5500, 60, jan(1, 0, 0))
	nowID := e.book(t, jan(5, 8, 30)) // not over yet at 9:00
	endedID := e.book(t, jan(5, 7, 0))
	e.exec(t, `UPDATE reservations SET end_at = $1 WHERE id = $2`, jan(5, 8, 30), endedID)
	friendID := insertFullCustomer(t, e.db, e.tenantID, "ベツ ジン", nil, nil, nil)
	insertWebBooking(t, e.db, e.tenantID, e.staffID, friendID, jan(7, 10, 0), jan(7, 11, 0), "ベツ ジン", "0312345678", "b@example.com", "friend")
	insertTreatmentRecord(t, e.db, e.tenantID, friendID, e.staffID, nil, "2027-01-04", nil)
	pastID := e.book(t, jan(4, 10, 0))
	cancelledID := e.book(t, jan(5, 11, 0))
	e.cancel(t, cancelledID)
	completedID := e.book(t, jan(5, 12, 0))
	e.exec(t, `UPDATE reservations SET status = 'completed' WHERE id = $1`, completedID)
	_, _ = pastID, cancelledID

	other5 := newAdminResvShop(t, e.db, "get-other5")
	other5.book(t, jan(5, 10, 0))

	rec1 := insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-03", nil)
	rec2 := insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-05", ip(5500))
	insertTreatmentRecordItem(t, e.db, e.tenantID, rec2, &e.menuID, "ワンカラー", 5500, ip(60))
	e.exec(t, `INSERT INTO treatment_record_items (tenant_id, treatment_record_id, menu_name, price, created_at) VALUES ($1, $2, '先の行', 0, now() - interval '1 hour')`, e.tenantID, rec2)
	e.exec(t, `INSERT INTO treatment_record_items (tenant_id, treatment_record_id, menu_name, price, deleted_at) VALUES ($1, $2, '消した行', 1, now())`, e.tenantID, rec2)
	// the same day as rec2, but made earlier
	rec0 := insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-05", ip(1))
	e.exec(t, `UPDATE treatment_records SET created_at = now() - interval '1 hour', content = '内容', note = '記録のメモ' WHERE id = $1`, rec0)
	deletedRec := insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-06", nil)
	e.exec(t, `UPDATE treatment_records SET deleted_at = now() WHERE id = $1`, deletedRec)

	staff2 := insertActiveStaff(t, e.db, e.tenantID, "スタッフ2")
	insertInactiveStaff(t, e.db, e.tenantID, "停止中")
	menu2 := insertMenuRow2(t, e.db, e.tenantID, "アート", 8800, 120, true)
	insertMenuRow2(t, e.db, e.tenantID, "停止メニュー", 1, 5, false)

	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	detail := decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID))

	assert.Equal(t, e.customerID, detail.Customer.ID)
	assert.Equal(t, "テスト タロウ", detail.Customer.NameKana)
	require.NotNil(t, detail.Customer.Name)
	assert.Equal(t, "山田 花子", *detail.Customer.Name)
	require.NotNil(t, detail.Customer.Phone)
	assert.Equal(t, "09012345678", *detail.Customer.Phone)
	require.NotNil(t, detail.Customer.Email)
	assert.Equal(t, "taro@example.com", *detail.Customer.Email)
	require.NotNil(t, detail.Customer.CounselingNote)
	assert.Equal(t, "問診", *detail.Customer.CounselingNote)
	require.NotNil(t, detail.Customer.Note)
	assert.Equal(t, "メモ", *detail.Customer.Note)

	assert.Equal(t, []string{nowID, futureID, laterID}, adminResvList{Reservations: detail.Upcoming}.ids())
	assert.Equal(t, e.staffID, detail.Upcoming[1].StaffID)
	require.Len(t, detail.Upcoming[1].Menus, 1)
	assert.Equal(t, &e.menuID, detail.Upcoming[1].Menus[0].MenuID)
	assert.Equal(t, []model.AdminStaffRef{{ID: e.staffID, Name: "スタッフ"}, {ID: staff2, Name: "スタッフ2"}}, detail.Staff)
	assert.Equal(t, []model.AdminMenuRef{
		{ID: e.menuID, Name: "ワンカラー", Price: 5500, DurationMinutes: 60},
		{ID: menu2, Name: "アート", Price: 8800, DurationMinutes: 120},
	}, detail.Menus)

	require.Len(t, detail.Records, 3)
	assert.Equal(t, "スタッフ", detail.Records[0].StaffName)
	assert.Equal(t, rec2, detail.Records[0].ID)
	assert.Equal(t, "2027-01-05", detail.Records[0].VisitedOn)
	require.NotNil(t, detail.Records[0].TotalPrice)
	assert.Equal(t, 5500, *detail.Records[0].TotalPrice)
	assert.Equal(t, []model.TreatmentRecordItem{
		{Name: "先の行"},
		{MenuID: &e.menuID, Name: "ワンカラー", Price: 5500, DurationMinutes: ip(60)},
	}, detail.Records[0].Items)
	assert.Equal(t, rec0, detail.Records[1].ID)
	assert.Equal(t, "内容", *detail.Records[1].Content)
	assert.Equal(t, "記録のメモ", *detail.Records[1].Note)
	assert.Equal(t, rec1, detail.Records[2].ID)
	assert.Empty(t, detail.Records[2].Items)
}

// ---------- test 6: 連絡先のマスク ----------

func TestCustomerGet_Mask(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), true)

	e.book(t, jan(5, 10, 0))

	w := doGetCustomer(t, r, "shop", e.token, e.customerID)
	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.NotContains(t, body, "09012345678")
	assert.NotContains(t, body, "taro@example.com")
	assert.NotContains(t, body, "taro@")
	assert.Contains(t, body, "090")
	assert.Contains(t, body, "t***")

	detail := decodeCustomer(t, w)
	assert.Equal(t, "090******78", *detail.Customer.Phone)
	assert.Equal(t, "t***@example.com", *detail.Customer.Email)
	require.Len(t, detail.Upcoming, 1)
	assert.Equal(t, "090******78", *detail.Upcoming[0].Phone)
	assert.Equal(t, "t***@example.com", *detail.Upcoming[0].Email)
}

// The same contacts, written into the request of the booking
func TestCustomer_MaskRequestNote(t *testing.T) {
	e := newAdminResvEnv(t)
	note := "連絡は090-1234-5678か０９０１２３４５６７８、+81 90 1234 5678、03(1234)5678へ。\nメールはtaro@example.comかｔａｒｏ＠example.comです。1/5 10:00、¥5500、2027-01-05"
	want := "連絡は***か***、***、***へ。\nメールは***か***です。1/5 10:00、¥5500、2027-01-05"
	add := func(day int) string {
		id := e.book(t, jan(day, 10, 0))
		e.exec(t, `UPDATE reservations SET request_note = $1 WHERE id = $2`, note, id)
		return id
	}
	add(20)
	doneID := add(5)

	for _, tc := range []struct {
		mask bool
		want string
	}{{true, want}, {false, note}} {
		admin := e.router(jan(5, 9, 0), tc.mask)
		r := newCustomerRouter(t, e, jan(5, 9, 0), tc.mask)
		version := 1
		if !tc.mask {
			version = 4
		}
		done := decodeAdminResv(t, e.complete(t, admin, doneID, version))
		assert.Equal(t, tc.want, *done.RequestNote)

		detail := decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID))
		assert.Equal(t, tc.want, *detail.Upcoming[0].RequestNote)
		assert.Equal(t, tc.want, *detail.Records[0].RequestNote)
		rec := decodeTreatmentRecord(t, e.updateRecord(t, r, *done.TreatmentRecordID, map[string]any{"staffId": e.staffID, "items": []any{}}))
		assert.Equal(t, tc.want, *rec.RequestNote)

		decodeAdminResv(t, e.post(t, admin, doneID, "reopen", version+2))
	}
}

// ---------- test 7: samePhone ----------

func TestCustomerGet_SamePhone(t *testing.T) {
	e := newAdminResvEnv(t)
	samePhoneID := insertFullCustomer(t, e.db, e.tenantID, "ヤマダ ハナコ", nil, sp("09012345678"), nil)
	insertFullCustomer(t, e.db, e.tenantID, "タナカ ジロウ", nil, sp("08011112222"), nil)
	other7 := newAdminResvShop(t, e.db, "sp-other7")
	insertFullCustomer(t, e.db, other7.tenantID, "ベツ テナント", nil, sp("09012345678"), nil)
	deletedSame := insertFullCustomer(t, e.db, e.tenantID, "サクジョ サマ", nil, sp("09012345678"), nil)
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id = $1`, deletedSame)

	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	detail := decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID))

	require.Len(t, detail.SamePhone, 1)
	assert.Equal(t, samePhoneID, detail.SamePhone[0].ID)
	assert.Equal(t, "ヤマダ ハナコ", detail.SamePhone[0].NameKana)
}

// ---------- test 1: 全項目の保存とGETの一致 ----------

func TestUpdateCustomer_AllFields(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	body := map[string]any{
		"updatedAt":      customerUpdatedAt(t, e.db, e.customerID),
		"lastNameKana":   "たなか",           // hiragana → normalized to katakana
		"firstNameKana":  "ﾀﾛｳ",           // half-width kana → normalized
		"name":           "田中　 太郎",        // full-width space + regular space → single space
		"phone":          "０９０ー１２３４ー５６７８", // full-width digits
		"email":          "taro@example.com",
		"counselingNote": "問診内容",
		"note":           "メモ内容",
	}
	resp := decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, body))
	assert.Equal(t, e.customerID, resp.Customer.ID)
	assert.Equal(t, "タナカ タロウ", resp.Customer.NameKana)
	require.NotNil(t, resp.Customer.Name)
	assert.Equal(t, "田中 太郎", *resp.Customer.Name)
	require.NotNil(t, resp.Customer.Phone)
	assert.Equal(t, "09012345678", *resp.Customer.Phone)
	require.NotNil(t, resp.Customer.Email)
	assert.Equal(t, "taro@example.com", *resp.Customer.Email)
	require.NotNil(t, resp.Customer.CounselingNote)
	assert.Equal(t, "問診内容", *resp.Customer.CounselingNote)
	require.NotNil(t, resp.Customer.Note)
	assert.Equal(t, "メモ内容", *resp.Customer.Note)

	var dbKana string
	require.NoError(t, e.db.QueryRow(`SELECT name_kana FROM customers WHERE id = $1`, e.customerID).Scan(&dbKana))
	assert.Equal(t, "タナカ タロウ", dbKana)

	detail := decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID))
	assert.Equal(t, resp.Customer, detail.Customer)
}

// ---------- test 2: phone/emailの省略・null・空と、name等の省略 ----------

func TestUpdateCustomer_OptionalFields(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	origPhone := "09012345678"
	origEmail := "taro@example.com"

	base := func() map[string]any {
		return map[string]any{
			"updatedAt":     customerUpdatedAt(t, e.db, e.customerID),
			"lastNameKana":  "テスト",
			"firstNameKana": "タロウ",
		}
	}

	// phone/email absent: not changed
	resp := decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, base()))
	require.NotNil(t, resp.Customer.Phone)
	assert.Equal(t, origPhone, *resp.Customer.Phone)
	require.NotNil(t, resp.Customer.Email)
	assert.Equal(t, origEmail, *resp.Customer.Email)

	// phone/email null: not changed
	b := base()
	b["phone"] = nil
	b["email"] = nil
	resp = decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, b))
	require.NotNil(t, resp.Customer.Phone)
	assert.Equal(t, origPhone, *resp.Customer.Phone)
	require.NotNil(t, resp.Customer.Email)
	assert.Equal(t, origEmail, *resp.Customer.Email)

	// phone/email empty string: cleared
	b = base()
	b["phone"] = ""
	b["email"] = ""
	resp = decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, b))
	assert.Nil(t, resp.Customer.Phone)
	assert.Nil(t, resp.Customer.Email)

	// name/counselingNote/note: absent, null, empty, whitespace-only → nil
	for _, nameVal := range []any{nil, "", "　"} {
		b = base()
		b["name"] = nameVal
		b["counselingNote"] = nameVal
		b["note"] = nameVal
		resp = decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, b))
		assert.Nil(t, resp.Customer.Name, "name=%v", nameVal)
		assert.Nil(t, resp.Customer.CounselingNote, "counselingNote=%v", nameVal)
		assert.Nil(t, resp.Customer.Note, "note=%v", nameVal)
	}
	// name absent
	b = base()
	resp = decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, b))
	assert.Nil(t, resp.Customer.Name)
}

// ---------- test 3: 検証 ----------

func TestUpdateCustomer_Validation(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	send := func(body map[string]any) *httptest.ResponseRecorder {
		return doUpdateCustomer(t, r, "shop", e.token, e.customerID, body)
	}
	good := func(body map[string]any) {
		w := send(body)
		assert.Equal(t, http.StatusOK, w.Code, "expected OK: %s", w.Body)
	}
	bad := func(body map[string]any, fields string) {
		w := send(body)
		assert.Equal(t, http.StatusBadRequest, w.Code, "expected 400: %s", w.Body)
		assert.JSONEq(t, `{"error":"invalid request","fields":`+fields+`}`, w.Body.String())
	}

	kana30 := strings.Repeat("ア", 30)
	kana31 := strings.Repeat("ア", 31)
	name50 := strings.Repeat("名", 50)
	name51 := strings.Repeat("名", 51)

	base := func() map[string]any {
		return map[string]any{
			"updatedAt":     customerUpdatedAt(t, e.db, e.customerID),
			"lastNameKana":  "テスト",
			"firstNameKana": "タロウ",
		}
	}

	// lastNameKana: exactly 30 passes, 31 fails
	b := base()
	b["lastNameKana"] = kana30
	good(b)
	b = base()
	b["lastNameKana"] = kana31
	bad(b, `["lastNameKana"]`)

	// firstNameKana: exactly 30 passes, 31 fails
	b = base()
	b["firstNameKana"] = kana30
	good(b)
	b = base()
	b["firstNameKana"] = kana31
	bad(b, `["firstNameKana"]`)

	// name: exactly 50 passes, 51 fails
	b = base()
	b["name"] = name50
	good(b)
	b = base()
	b["name"] = name51
	bad(b, `["name"]`)

	// phone invalid cases
	for _, phone := range []string{"090******78", "x", "t***@example.com"} {
		b = base()
		b["phone"] = phone
		bad(b, `["phone"]`)
	}

	// email invalid cases
	for _, email := range []string{"x", "t***@example.com"} {
		b = base()
		b["email"] = email
		bad(b, `["email"]`)
	}

	// name: control characters
	b = base()
	b["name"] = "田中\x00太郎"
	bad(b, `["name"]`)

	// counselingNote and note: exactly 2000 passes, 2001 fails
	for _, field := range []string{"counselingNote", "note"} {
		b = base()
		b[field] = strings.Repeat("あ", 2000)
		good(b)
		b = base()
		b[field] = strings.Repeat("あ", 2001)
		bad(b, `["`+field+`"]`)
	}

	// wrong types
	for _, field := range []string{"updatedAt", "lastNameKana", "firstNameKana", "name", "phone", "email", "counselingNote", "note"} {
		b = base()
		b[field] = 1
		bad(b, `["`+field+`"]`)
	}

	// unknown field: fields is empty
	bad(map[string]any{
		"updatedAt":    customerUpdatedAt(t, e.db, e.customerID),
		"lastNameKana": "テスト", "firstNameKana": "タロウ",
		"unknown": "x",
	}, `[]`)

	// all wrong fields in correct order
	w := send(map[string]any{
		"updatedAt":      nil,
		"lastNameKana":   kana31,
		"firstNameKana":  kana31,
		"name":           name51,
		"phone":          "x",
		"email":          "x",
		"counselingNote": strings.Repeat("あ", 2001),
		"note":           strings.Repeat("あ", 2001),
	})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error":"invalid request","fields":["updatedAt","lastNameKana","firstNameKana","name","phone","email","counselingNote","note"]}`, w.Body.String())
}

// ---------- test 4: どの項目も上限いっぱい（4バイトの文字） ----------

func TestUpdateCustomer_LargestBody(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	long, name, kana := strings.Repeat("💅", 2000), strings.Repeat("💅", 50), strings.Repeat("ア", 30)
	resp := decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt": customerUpdatedAt(t, e.db, e.customerID), "lastNameKana": kana, "firstNameKana": kana,
		"name": name, "phone": "09012345678", "email": "taro@example.com", "counselingNote": long, "note": long,
	}))
	assert.Equal(t, kana+" "+kana, resp.Customer.NameKana)
	assert.Equal(t, name, *resp.Customer.Name)
	assert.Equal(t, long, *resp.Customer.CounselingNote)
	assert.Equal(t, long, *resp.Customer.Note)
}

// ---------- test 5: 連絡先を隠すとき ----------

func TestUpdateCustomer_Mask(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), true)

	at := customerUpdatedAt(t, e.db, e.customerID)

	// save without phone/email: DB not changed
	body := map[string]any{
		"updatedAt":     at,
		"lastNameKana":  "テスト",
		"firstNameKana": "タロウ",
	}
	w := doUpdateCustomer(t, r, "shop", e.token, e.customerID, body)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "09012345678")
	assert.NotContains(t, w.Body.String(), "taro@example.com")

	// DB values unchanged
	var dbPhone, dbEmail *string
	require.NoError(t, e.db.QueryRow(`SELECT phone_number, email FROM customers WHERE id = $1`, e.customerID).Scan(&dbPhone, &dbEmail))
	require.NotNil(t, dbPhone)
	assert.Equal(t, "09012345678", *dbPhone)
	require.NotNil(t, dbEmail)
	assert.Equal(t, "taro@example.com", *dbEmail)

	// new contacts are hidden in the response, too
	body["updatedAt"] = customerUpdatedAt(t, e.db, e.customerID)
	body["phone"], body["email"] = "08011112222", "hanako@example.com"
	resp := decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, body))
	assert.Equal(t, "080******22", *resp.Customer.Phone)
	assert.Equal(t, "h***@example.com", *resp.Customer.Email)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM customers WHERE id = $1 AND phone_number = '08011112222' AND email = 'hanako@example.com'`, e.customerID))
}

// ---------- test 6: カナ+電話番号の重複 ----------

func TestUpdateCustomer_CustomerExists(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	other := insertFullCustomer(t, e.db, e.tenantID, "タナカ タロウ", nil, sp("08011112222"), nil)
	otherShop := newAdminResvShop(t, e.db, "upd6-other")
	insertFullCustomer(t, e.db, otherShop.tenantID, "ホカ ミセ", nil, sp("08033334444"), nil)

	save := func(lastKana, firstKana, phone string) *httptest.ResponseRecorder {
		return doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
			"updatedAt":     customerUpdatedAt(t, e.db, e.customerID),
			"lastNameKana":  lastKana,
			"firstNameKana": firstKana,
			"phone":         phone,
		})
	}

	// same kana + same phone → 409 customer exists
	before := decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID)).Customer
	w := save("タナカ", "タロウ", "08011112222")
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"customer exists"}`, w.Body.String())
	assert.Equal(t, before, decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID)).Customer)

	// the same customer in another shop → ok
	assert.Equal(t, http.StatusOK, save("ホカ", "ミセ", "08033334444").Code)

	// only kana same → ok
	w = save("タナカ", "タロウ", "08099990000")
	assert.Equal(t, http.StatusOK, w.Code)

	// only phone same → ok
	w = save("テスト", "タロウ", "08011112222")
	assert.Equal(t, http.StatusOK, w.Code)

	// other is deleted → ok
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id = $1`, other)
	w = save("タナカ", "タロウ", "08011112222")
	assert.Equal(t, http.StatusOK, w.Code)

	// phone nil → ok (no duplicate)
	w2 := doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt":     customerUpdatedAt(t, e.db, e.customerID),
		"lastNameKana":  "タナカ",
		"firstNameKana": "タロウ",
		"phone":         "",
	})
	assert.Equal(t, http.StatusOK, w2.Code)
}

// ---------- test 7: version conflict ----------

func TestUpdateCustomer_VersionConflict(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	opened := customerUpdatedAt(t, e.db, e.customerID)

	// save once
	resp1 := decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt":     opened,
		"lastNameKana":  "テスト",
		"firstNameKana": "タロウ",
		"note":          "first",
	}))
	assert.NotEqual(t, opened, resp1.Customer.UpdatedAt)

	// save with old updatedAt → 409
	w := doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt":     opened,
		"lastNameKana":  "テスト",
		"firstNameKana": "タロウ",
		"note":          "second",
	})
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"version conflict"}`, w.Body.String())

	assert.Equal(t, resp1.Customer, decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID)).Customer)

	// save with response updatedAt → ok
	resp2 := decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt":     resp1.Customer.UpdatedAt,
		"lastNameKana":  "テスト",
		"firstNameKana": "タロウ",
		"note":          "third",
	}))
	require.NotNil(t, resp2.Customer.Note)
	assert.Equal(t, "third", *resp2.Customer.Note)
}

// ---------- test 8: samePhone が新しい番号になる ----------

func TestUpdateCustomer_SamePhoneUpdates(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	newPhone := "08011112222"
	insertFullCustomer(t, e.db, e.tenantID, "モト オナジ", nil, sp("09012345678"), nil)
	friend := insertFullCustomer(t, e.db, e.tenantID, "フレンド サマ", nil, sp(newPhone), nil)

	resp := decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt":     customerUpdatedAt(t, e.db, e.customerID),
		"lastNameKana":  "テスト",
		"firstNameKana": "タロウ",
		"phone":         newPhone,
	}))
	require.Len(t, resp.SamePhone, 1)
	assert.Equal(t, friend, resp.SamePhone[0].ID)
	assert.Equal(t, "フレンド サマ", resp.SamePhone[0].NameKana)
}

// ---------- test 9: 予約の控え・施術記録・他顧客は変わらない ----------

func TestUpdateCustomer_OtherDataUnchanged(t *testing.T) {
	e := newAdminResvEnv(t)
	now := func() time.Time { return jan(7, 9, 0) }
	r := newCustomerRouter(t, e, now(), false)

	recID := e.completeForRecord(t, jan(6, 10, 0), "もと")
	e.book(t, jan(10, 10, 0))
	otherID := insertFullCustomer(t, e.db, e.tenantID, "タナカ ハナコ", sp("田中"), sp("09012345678"), sp("hanako@example.com"))

	// everything about this customer except the basic information, and the other customer
	read := func() (model.CustomerDetail, model.CustomerInfo) {
		mine := decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID))
		mine.Customer, mine.SamePhone = model.CustomerInfo{}, nil
		return mine, decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, otherID)).Customer
	}
	mineBefore, otherBefore := read()
	require.Len(t, mineBefore.Records, 1)
	require.Equal(t, recID, mineBefore.Records[0].ID)
	require.Len(t, mineBefore.Upcoming, 1)
	otherBookingID := insertWebBooking(t, e.db, e.tenantID, e.staffID, otherID, jan(11, 10, 0), jan(11, 11, 0),
		"タナカ ハナコ", "09012345678", "hanako@example.com", "other-customer")

	decodeUpdateCustomer(t, doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt": customerUpdatedAt(t, e.db, e.customerID), "lastNameKana": "アタラシイ", "firstNameKana": "ナマエ",
		"phone": "08011112222", "email": "new@example.com", "note": "x",
	}))
	mineAfter, otherAfter := read()
	// bookings show the new name and phone number, the email entered for them, and the updated customerNote
	mineBefore.Upcoming[0].NameKana, mineBefore.Upcoming[0].Phone = sp("アタラシイ ナマエ"), sp("08011112222")
	mineBefore.Upcoming[0].CustomerNote = sp("x")
	assert.Equal(t, mineBefore, mineAfter)
	assert.Equal(t, "taro@example.com", *mineAfter.Upcoming[0].Email)
	for _, path := range []string{"", "/recent"} {
		list := e.list(t, e.router(now(), false), path).Reservations
		require.NotEmpty(t, list)
		for _, res := range list {
			want := "アタラシイ ナマエ/08011112222/taro@example.com"
			if res.ID == otherBookingID {
				want = "タナカ ハナコ/09012345678/hanako@example.com"
			}
			assert.Equal(t, want, *res.NameKana+"/"+*res.Phone+"/"+*res.Email, path)
		}
	}
	assert.Equal(t, otherBefore, otherAfter)
	// what the customer entered is kept in the database
	assert.Equal(t, 2, e.count(t, `SELECT count(*) FROM reservations WHERE guest_name_kana = 'テスト タロウ' AND guest_phone = '09012345678' AND guest_email = 'taro@example.com'`))

	// a web booking with the new name and phone number belongs to this customer
	body := resvBody(e.menuID, "13:00", "00000000-0000-4000-8000-000000000001")
	body["lastNameKana"], body["firstNameKana"], body["phone"] = "アタラシイ", "ナマエ", "08011112222"
	w := doPostReserve(t, newResvRouterDB(t, e.db, now), "shop", body)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM reservations WHERE customer_id = $1 AND start_at = $2`, e.customerID, jan(8, 13, 0)))
}

// ---------- test 10: 認証エラー・不正なID ----------

func TestUpdateCustomer_Auth(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	other10 := newAdminResvShop(t, e.db, "upd10-other")

	validBody := func() map[string]any {
		return map[string]any{
			"updatedAt":     customerUpdatedAt(t, e.db, e.customerID),
			"lastNameKana":  "テスト",
			"firstNameKana": "タロウ",
		}
	}

	// no token → 401
	assert.Equal(t, http.StatusUnauthorized, doUpdateCustomer(t, r, "shop", "", e.customerID, validBody()).Code)
	// other tenant's token → 404
	assert.Equal(t, http.StatusNotFound, doUpdateCustomer(t, r, "shop", other10.token, e.customerID, validBody()).Code)
	// other tenant's customer → 404
	assert.Equal(t, http.StatusNotFound, doUpdateCustomer(t, r, "shop", e.token, other10.customerID, validBody()).Code)

	// deleted customer → 404
	deleted := insertFullCustomer(t, e.db, e.tenantID, "サクジョ ズミ", nil, nil, nil)
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id = $1`, deleted)
	assert.Equal(t, http.StatusNotFound, doUpdateCustomer(t, r, "shop", e.token, deleted, validBody()).Code)

	// non-UUID → 404
	assert.Equal(t, http.StatusNotFound, doUpdateCustomer(t, r, "shop", e.token, "not-a-uuid", validBody()).Code)
}

// ---------- test 11: DBエラーでPIIが漏れない ----------

func TestUpdateCustomer_RollbackOnFailure(t *testing.T) {
	e := newAdminResvEnv(t)
	e.exec(t, `UPDATE customers SET name = 'テスト 氏名', counseling_note = 'ひみつの問診', note = 'ひみつのメモ' WHERE id = $1`, e.customerID)

	e.exec(t, `
		CREATE FUNCTION fail_customer_update() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'fail テスト 氏名 09012345678 taro@example.com ひみつの問診 ひみつのメモ'; END $$;
		CREATE TRIGGER fail_customer_update BEFORE UPDATE ON customers FOR EACH ROW EXECUTE FUNCTION fail_customer_update()`)

	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	w := doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
		"updatedAt":     customerUpdatedAt(t, e.db, e.customerID),
		"lastNameKana":  "テスト",
		"firstNameKana": "タロウ",
	})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal error"}`, w.Body.String())

	for _, pii := range []string{"テスト 氏名", "09012345678", "taro@example.com", "ひみつの問診", "ひみつのメモ"} {
		assert.NotContains(t, w.Body.String(), pii, "response body")
		assert.NotContains(t, logged.String(), pii, "log")
	}
}

// ---------- test 12: 同時更新 ----------

func TestUpdateCustomer_ConcurrentUpdate(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	opened := customerUpdatedAt(t, e.db, e.customerID)

	results := make([]*httptest.ResponseRecorder, 5)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			results[i] = doUpdateCustomer(t, r, "shop", e.token, e.customerID, map[string]any{
				"updatedAt":     opened,
				"lastNameKana":  "テスト",
				"firstNameKana": "タロウ",
				"note":          string(rune('A' + i)),
			})
		})
	}
	wg.Wait()
	assert.Equal(t, map[string]int{"200": 1, "409 version conflict": 4}, countResults(results))
}

// ---------- test 13: startTime/endTime ----------

func TestUpdateCustomer_StartEndTime(t *testing.T) {
	e := newAdminResvEnv(t)

	// 8:00 JST = 23:00 UTC previous day
	start := time.Date(2027, 1, 5, 23, 0, 0, 0, time.UTC)
	end := time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC)
	resvID := e.book(t, jan(5, 10, 0))
	e.exec(t, `UPDATE reservations SET start_at = $1, end_at = $2 WHERE id = $3`, start, end, resvID)
	r8 := e.router(jan(5, 10, 0), false)
	res := decodeAdminResv(t, e.complete(t, r8, resvID, 1))
	require.NotNil(t, res.TreatmentRecordID)
	recID := *res.TreatmentRecordID

	// no-reservation record
	noResvRecID := insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-04", nil)

	cr := newCustomerRouter(t, e, jan(5, 11, 0), false)
	detail := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID))

	var withResv, withoutResv *model.TreatmentRecord
	for i := range detail.Records {
		if detail.Records[i].ID == recID {
			withResv = &detail.Records[i]
		}
		if detail.Records[i].ID == noResvRecID {
			withoutResv = &detail.Records[i]
		}
	}
	require.NotNil(t, withResv)
	require.NotNil(t, withoutResv)

	require.NotNil(t, withResv.StartTime)
	assert.Equal(t, "08:00", *withResv.StartTime)
	require.NotNil(t, withResv.EndTime)
	assert.Equal(t, "09:00", *withResv.EndTime)

	assert.Nil(t, withoutResv.StartTime)
	assert.Nil(t, withoutResv.EndTime)

	// PUT treatment record response has same values
	trRec := decodeTreatmentRecord(t, e.updateRecord(t, cr, recID, map[string]any{"staffId": e.staffID, "items": []any{}}))
	assert.Equal(t, withResv.StartTime, trRec.StartTime)
	assert.Equal(t, withResv.EndTime, trRec.EndTime)

	trRec2 := decodeTreatmentRecord(t, e.updateRecord(t, cr, noResvRecID, map[string]any{"staffId": e.staffID, "items": []any{}}))
	assert.Nil(t, trRec2.StartTime)
	assert.Nil(t, trRec2.EndTime)
}

// ---------- sort tests ----------

// 1. 50音順のICU並び順
func TestCustomerSearch_KanaSortOrder(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	kato := insertFullCustomer(t, e.db, e.tenantID, "カトウ ケイコ", nil, nil, nil)
	gamo := insertFullCustomer(t, e.db, e.tenantID, "ガモウ ハナコ", nil, nil, nil)
	kawai := insertFullCustomer(t, e.db, e.tenantID, "カワイ サクラ", nil, nil, nil)
	van := insertFullCustomer(t, e.db, e.tenantID, "ヴァン タロウ", nil, nil, nil)
	ueda := insertFullCustomer(t, e.db, e.tenantID, "ウエダ ジロウ", nil, nil, nil)
	pak := insertFullCustomer(t, e.db, e.tenantID, "パク ミン", nil, nil, nil)
	hayashi := insertFullCustomer(t, e.db, e.tenantID, "ハヤシ ケン", nil, nil, nil)
	abeHanako := insertFullCustomer(t, e.db, e.tenantID, "アベ ハナコ", nil, nil, nil)
	abekawaT := insertFullCustomer(t, e.db, e.tenantID, "アベカワ タロウ", nil, nil, nil)

	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{}))

	ids := make([]string, len(resp.Customers))
	for i, c := range resp.Customers {
		ids[i] = c.ID
	}
	indexOf := func(id string) int {
		for i, s := range ids {
			if s == id {
				return i
			}
		}
		return -1
	}

	assert.Less(t, indexOf(van), indexOf(ueda), "ヴァン before ウエダ")
	assert.Less(t, indexOf(kato), indexOf(gamo), "カトウ before ガモウ")
	assert.Less(t, indexOf(gamo), indexOf(kawai), "ガモウ before カワイ")
	assert.Less(t, indexOf(pak), indexOf(hayashi), "パク before ハヤシ")
	assert.Less(t, indexOf(abeHanako), indexOf(abekawaT), "アベ ハナコ before アベカワ タロウ")
}

// 2. 来店が新しい順と古い順：記録がない人が最後、同じ日は50音順、削除扱いの記録は数えない
func TestCustomerSearch_VisitedSort(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	aID := insertFullCustomer(t, e.db, e.tenantID, "アカシ ハナコ", nil, nil, nil)
	bID := insertFullCustomer(t, e.db, e.tenantID, "イマイ サクラ", nil, nil, nil)
	noRec1 := insertFullCustomer(t, e.db, e.tenantID, "ウエダ タロウ", nil, nil, nil)
	noRec2 := insertFullCustomer(t, e.db, e.tenantID, "ウノ ジロウ", nil, nil, nil)

	insertTreatmentRecord(t, e.db, e.tenantID, aID, e.staffID, nil, "2027-01-10", nil)
	insertTreatmentRecord(t, e.db, e.tenantID, bID, e.staffID, nil, "2027-01-05", nil)
	// the same day as bID, and before it in kana
	sameDay := insertFullCustomer(t, e.db, e.tenantID, "イシイ ジロウ", nil, nil, nil)
	insertTreatmentRecord(t, e.db, e.tenantID, sameDay, e.staffID, nil, "2027-01-05", nil)
	// deleted record for bID: must not affect sort
	del := insertTreatmentRecord(t, e.db, e.tenantID, bID, e.staffID, nil, "2027-01-15", nil)
	e.exec(t, `UPDATE treatment_records SET deleted_at = now() WHERE id = $1`, del)

	idOrder := func(sort string) func(string) int {
		resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"sort": sort}))
		m := map[string]int{}
		for i, c := range resp.Customers {
			m[c.ID] = i
		}
		return func(id string) int { return m[id] }
	}

	desc := idOrder("visitedDesc")
	assert.Less(t, desc(aID), desc(bID), "visitedDesc: newer first")
	assert.Less(t, desc(sameDay), desc(bID), "visitedDesc: same day in kana order")
	assert.Less(t, desc(bID), desc(noRec1), "visitedDesc: visited before no-record")
	assert.Less(t, desc(noRec1), desc(noRec2), "visitedDesc: no-record 50音順 (ウエダ<ウノ)")

	asc := idOrder("visitedAsc")
	assert.Less(t, asc(sameDay), asc(bID), "visitedAsc: same day in kana order")
	assert.Less(t, asc(bID), asc(aID), "visitedAsc: older first")
	assert.Less(t, asc(aID), asc(noRec1), "visitedAsc: visited before no-record")
	assert.Less(t, asc(noRec1), asc(noRec2), "visitedAsc: no-record 50音順 (ウエダ<ウノ)")
}

// 3. 来店順で51人以上いるとき、1ページ目と2ページ目に同じ人が出ない、抜けない
func TestCustomerSearch_VisitedSortPaging(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	for i := range 52 {
		id := insertFullCustomer(t, e.db, e.tenantID, fmt.Sprintf("ア%02d テスト", i), nil, nil, nil)
		if i%2 == 0 {
			insertTreatmentRecord(t, e.db, e.tenantID, id, e.staffID, nil, fmt.Sprintf("2027-01-%02d", (i%28)+1), nil)
		}
	}

	page1 := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"sort": "visitedDesc"}))
	assert.True(t, page1.HasNext)
	assert.Len(t, page1.Customers, 50)

	page2 := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"sort": "visitedDesc", "page": 2}))
	assert.False(t, page2.HasNext)

	seen := map[string]bool{}
	for _, c := range page1.Customers {
		assert.False(t, seen[c.ID], "duplicate on page 1: %s", c.ID)
		seen[c.ID] = true
	}
	for _, c := range page2.Customers {
		assert.False(t, seen[c.ID], "duplicate on page 2: %s", c.ID)
		seen[c.ID] = true
	}
	// 52 inserted + 1 from env = 53
	assert.Equal(t, 53, len(seen))
}

// 4. kanaRows：51人以上で、2ページ目から始まる行のpageとcustomerIdが正しい
func TestCustomerSearch_KanaRowsPages(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	// 50 ア行 customers → fills page 1 entirely (existing テスト タロウ is in タ行)
	aIDs := make([]string, 50)
	for i := range 50 {
		aIDs[i] = insertFullCustomer(t, e.db, e.tenantID, fmt.Sprintf("ア%02d テスト", i), nil, nil, nil)
	}
	ka1 := insertFullCustomer(t, e.db, e.tenantID, "カアト ハナコ", nil, nil, nil)

	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{}))
	assert.True(t, resp.HasNext)

	kanaMap := map[string]model.KanaRow{}
	for _, kr := range resp.KanaRows {
		kanaMap[kr.Row] = kr
	}

	require.Contains(t, kanaMap, "ア")
	assert.Equal(t, 1, kanaMap["ア"].Page)
	assert.Equal(t, aIDs[0], kanaMap["ア"].CustomerID)

	require.Contains(t, kanaMap, "カ")
	assert.Equal(t, 2, kanaMap["カ"].Page)
	assert.Equal(t, ka1, kanaMap["カ"].CustomerID)

	// Opening page 2 must contain ka1
	page2 := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"page": 2}))
	found := false
	for _, c := range page2.Customers {
		if c.ID == ka1 {
			found = true
		}
	}
	assert.True(t, found, "ka1 must appear on page 2")
}

// 5. kanaRows：ガ,パ,ヴ,ヵ,ンで始まる人が表のとおりの行に入る。該当する人がいない行は入らない
func TestCustomerSearch_KanaRowsMapping(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	insertFullCustomer(t, e.db, e.tenantID, "ガトウ ハナコ", nil, nil, nil) // ガ → カ
	insertFullCustomer(t, e.db, e.tenantID, "パク ミン", nil, nil, nil)   // パ → ハ
	insertFullCustomer(t, e.db, e.tenantID, "ヴァン タロウ", nil, nil, nil) // ヴ → ア
	insertFullCustomer(t, e.db, e.tenantID, "ヵ テスト", nil, nil, nil)   // ヵ → カ
	insertFullCustomer(t, e.db, e.tenantID, "ン テスト", nil, nil, nil)   // ン → ワ

	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{}))

	rows := map[string]bool{}
	for _, kr := range resp.KanaRows {
		rows[kr.Row] = true
	}

	assert.True(t, rows["ア"], "ヴ→ア")
	assert.True(t, rows["カ"], "ガ,ヵ→カ")
	assert.True(t, rows["タ"], "テスト タロウ from env→タ")
	assert.True(t, rows["ハ"], "パ→ハ")
	assert.True(t, rows["ワ"], "ン→ワ")

	assert.False(t, rows["サ"], "サ: no customers")
	assert.False(t, rows["ナ"], "ナ: no customers")
	assert.False(t, rows["マ"], "マ: no customers")
	assert.False(t, rows["ヤ"], "ヤ: no customers")
	assert.False(t, rows["ラ"], "ラ: no customers")
}

// 6. kanaRows：検索しているときは見つかった人だけ、来店順のときは[]、0人のときも[]
func TestCustomerSearch_KanaRowsFilter(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	insertFullCustomer(t, e.db, e.tenantID, "アオキ ハナコ", nil, nil, nil)
	insertFullCustomer(t, e.db, e.tenantID, "カトウ サクラ", nil, nil, nil)

	// search with query: only matching customers determine kanaRows
	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": "アオキ"}))
	require.Len(t, resp.Customers, 1)
	require.Len(t, resp.KanaRows, 1)
	assert.Equal(t, "ア", resp.KanaRows[0].Row)

	// visitedDesc → kanaRows is [] not null
	resp = decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"sort": "visitedDesc"}))
	assert.NotNil(t, resp.KanaRows)
	assert.Empty(t, resp.KanaRows)

	// visitedAsc → kanaRows is [] not null
	resp = decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"sort": "visitedAsc"}))
	assert.NotNil(t, resp.KanaRows)
	assert.Empty(t, resp.KanaRows)

	// 0 results → kanaRows is [] not null
	resp = decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"query": "ゼロケッカ"}))
	assert.Empty(t, resp.Customers)
	assert.NotNil(t, resp.KanaRows)
	assert.Empty(t, resp.KanaRows)
}

// 7. kanaRows：他の店舗の人と削除扱いの人を含めない
func TestCustomerSearch_KanaRowsIsolation(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	other7 := newAdminResvShop(t, e.db, "kana7-other")
	insertFullCustomer(t, e.db, other7.tenantID, "アオキ ハナコ", nil, nil, nil)

	deleted := insertFullCustomer(t, e.db, e.tenantID, "アカシ サクラ", nil, nil, nil)
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id = $1`, deleted)

	resp := decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{}))

	rows := map[string]bool{}
	for _, kr := range resp.KanaRows {
		rows[kr.Row] = true
	}

	// ア row must not appear (both ア customers are excluded)
	assert.False(t, rows["ア"], "other-tenant and deleted customers must not appear in kanaRows")
	// existing テスト タロウ (タ row) is the only customer
	assert.True(t, rows["タ"])
}

// 8. sortの誤り（"x"、""、1）は400と["sort"]。nullと省略は50音順
func TestCustomerSearch_SortValidation(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)

	long := strings.Repeat("ア", 51)

	for _, body := range []map[string]any{
		{"sort": "x"},
		{"sort": ""},
		{"sort": 1},
	} {
		w := doSearch(t, r, "shop", e.token, body)
		assert.Equal(t, http.StatusBadRequest, w.Code, body)
		assert.JSONEq(t, `{"error":"invalid request","fields":["sort"]}`, w.Body.String(), body)
	}

	// null and omitted → 200
	decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"sort": nil}))
	decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{}))

	// valid values → 200
	for _, sort := range []string{"kana", "visitedDesc", "visitedAsc"} {
		decodeSearch(t, doSearch(t, r, "shop", e.token, map[string]any{"sort": sort}))
	}

	// fields order: query, page, sort
	w := doSearch(t, r, "shop", e.token, map[string]any{"query": long, "page": 0, "sort": "x"})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error":"invalid request","fields":["query","page","sort"]}`, w.Body.String())
}

// ---------- test 14: 認証（顧客API） ----------

func TestCustomerAuth(t *testing.T) {
	e := newAdminResvEnv(t)
	r := newCustomerRouter(t, e, jan(5, 9, 0), false)
	other14 := newAdminResvShop(t, e.db, "auth14-other")
	stranger := other14.token

	otherCustomerID := other14.customerID
	otherRecID := insertTreatmentRecord(t, e.db, other14.tenantID, other14.customerID, other14.staffID, nil, "2027-01-05", nil)

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/admin/tenants/shop/customers/search"},
		{http.MethodGet, "/api/admin/tenants/shop/customers/" + e.customerID},
		{http.MethodPut, "/api/admin/tenants/shop/treatment-records/00000000-0000-0000-0000-000000000000"},
	} {
		body := map[string]any{"staffId": e.staffID, "updatedAt": "x", "items": []any{}}
		assert.Equal(t, http.StatusUnauthorized, doMenuRequest(t, r, tc.method, tc.path, "", body).Code, tc)
		assert.Equal(t, http.StatusNotFound, doMenuRequest(t, r, tc.method, tc.path, stranger, body).Code, tc)
	}

	deleted := insertFullCustomer(t, e.db, e.tenantID, "サクジョ ズミ", nil, nil, nil)
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id = $1`, deleted)
	for _, id := range []string{otherCustomerID, deleted, "00000000-0000-0000-0000-000000000000", "x"} {
		assert.Equal(t, http.StatusNotFound, doGetCustomer(t, r, "shop", e.token, id).Code, id)
	}
	assert.Equal(t, http.StatusNotFound, doMenuRequest(t, r, http.MethodPut, "/api/admin/tenants/shop/treatment-records/x", e.token, map[string]any{}).Code)

	w := doMenuRequest(t, r, http.MethodPut, "/api/admin/tenants/shop/treatment-records/"+otherRecID, e.token,
		map[string]any{"staffId": e.staffID, "updatedAt": "x", "counselingNote": "", "items": []any{}})
	assert.Equal(t, http.StatusNotFound, w.Code)
}
