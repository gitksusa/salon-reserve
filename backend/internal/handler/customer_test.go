package handler_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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
	admin.PUT("/treatment-records/:recordId", trH.UpdateTreatmentRecord)
	return r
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
			version = 3
		}
		done := decodeAdminResv(t, e.post(t, admin, doneID, "complete", version))
		assert.Equal(t, tc.want, *done.RequestNote)

		detail := decodeCustomer(t, doGetCustomer(t, r, "shop", e.token, e.customerID))
		assert.Equal(t, tc.want, *detail.Upcoming[0].RequestNote)
		assert.Equal(t, tc.want, *detail.Records[0].RequestNote)
		rec := decodeTreatmentRecord(t, e.updateRecord(t, r, *done.TreatmentRecordID, map[string]any{"staffId": e.staffID, "items": []any{}}))
		assert.Equal(t, tc.want, *rec.RequestNote)

		decodeAdminResv(t, e.post(t, admin, doneID, "reopen", version+1))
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
		map[string]any{"staffId": e.staffID, "updatedAt": "x", "items": []any{}})
	assert.Equal(t, http.StatusNotFound, w.Code)
}
