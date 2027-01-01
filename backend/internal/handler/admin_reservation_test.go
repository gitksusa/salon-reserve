package handler_test

import (
	"bytes"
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

// adminResvEnv is one tenant ("shop") with a staff member, a customer and an owner.
type adminResvEnv struct {
	db                          *sql.DB
	tenantID, staffID, menuID   string
	customerID, token, basePath string
	bookings                    int
}

func newAdminResvEnv(t *testing.T) *adminResvEnv {
	t.Helper()
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)
	return newAdminResvShop(t, db, "shop")
}

func newAdminResvShop(t *testing.T, db *sql.DB, slug string) *adminResvEnv {
	t.Helper()
	e := &adminResvEnv{db: db, basePath: "/api/admin/tenants/" + slug + "/reservations"}
	e.tenantID = insertTenant(t, db, slug, slug)
	_, err := db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, e.tenantID)
	require.NoError(t, err)
	e.staffID = insertActiveStaff(t, db, e.tenantID, "スタッフ")
	e.menuID = insertMenuRow2(t, db, e.tenantID, "ワンカラー", 5500, 60, true)
	require.NoError(t, db.QueryRow(
		`INSERT INTO customers (tenant_id, name_kana, phone_number, email) VALUES ($1, 'テスト タロウ', '09012345678', 'taro@example.com') RETURNING id`,
		e.tenantID).Scan(&e.customerID))
	e.token = newMenuOwner(t, db, e.tenantID, slug+"@example.com")
	return e
}

// jan returns a time in January 2027 in Japan.
func jan(day, hour, minute int) time.Time {
	return time.Date(2027, 1, day, hour, minute, 0, 0, resvJST)
}

// book adds a one hour web booking.
func (e *adminResvEnv) book(t *testing.T, start time.Time) string {
	t.Helper()
	e.bookings++
	return insertWebBooking(t, e.db, e.tenantID, e.staffID, e.customerID, start, start.Add(time.Hour),
		"テスト タロウ", "09012345678", "taro@example.com", fmt.Sprintf("key-%d", e.bookings))
}

func (e *adminResvEnv) addItem(t *testing.T, reservationID, name string, price, minutes int, createdAt time.Time) {
	t.Helper()
	e.exec(t, `INSERT INTO reservation_items (tenant_id, reservation_id, menu_id, menu_name, price, duration_minutes, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, e.tenantID, reservationID, e.menuID, name, price, minutes, createdAt)
}

func (e *adminResvEnv) cancel(t *testing.T, id string) {
	t.Helper()
	e.exec(t, `UPDATE reservations SET status = 'cancelled', cancelled_at = now(), cancelled_by = 'customer' WHERE id = $1`, id)
}

func (e *adminResvEnv) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := e.db.Exec(query, args...)
	require.NoError(t, err)
}

func (e *adminResvEnv) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, e.db.QueryRow(query, args...).Scan(&n))
	return n
}

// state returns "status/version" of a reservation.
func (e *adminResvEnv) state(t *testing.T, id string) string {
	t.Helper()
	var s string
	require.NoError(t, e.db.QueryRow(`SELECT status || '/' || version FROM reservations WHERE id = $1`, id).Scan(&s))
	return s
}

func (e *adminResvEnv) router(now time.Time, maskContacts bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := handler.NewAdminReservationHandler(repository.NewAdminReservationRepository(e.db), func() time.Time { return now }, maskContacts)
	r := gin.New()
	admin := r.Group("/api/admin/tenants/:slug",
		middleware.RequireAuth(repository.NewUserRepository(e.db), testJWTKey),
		middleware.RequireTenant(repository.NewTenantRepository(e.db)))
	admin.GET("/reservations", h.ListReservationsByDate)
	admin.GET("/reservations/recent", h.ListRecentReservations)
	admin.POST("/reservations/:reservationId/complete", h.CompleteReservation)
	admin.POST("/reservations/:reservationId/reopen", h.ReopenReservation)
	return r
}

type adminResvList struct {
	Today        string                   `json:"today"`
	From         string                   `json:"from"`
	Reservations []model.AdminReservation `json:"reservations"`
}

func (l adminResvList) ids() []string {
	ids := []string{}
	for _, r := range l.Reservations {
		ids = append(ids, r.ID)
	}
	return ids
}

func (e *adminResvEnv) list(t *testing.T, r *gin.Engine, path string) adminResvList {
	t.Helper()
	w := doMenuRequest(t, r, http.MethodGet, e.basePath+path, e.token, nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var l adminResvList
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &l))
	return l
}

// post sends "complete" or "reopen".
func (e *adminResvEnv) post(t *testing.T, r *gin.Engine, id, action string, version int) *httptest.ResponseRecorder {
	t.Helper()
	return doMenuRequest(t, r, http.MethodPost, e.basePath+"/"+id+"/"+action, e.token, map[string]any{"version": version})
}

func decodeAdminResv(t *testing.T, w *httptest.ResponseRecorder) model.AdminReservation {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp struct {
		Reservation model.AdminReservation `json:"reservation"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp.Reservation
}

// ---------- 一覧 ----------

func TestAdminReservations_ByDate(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 9, 0), false)
	assert.Equal(t, []string{}, e.list(t, r, "?from=2027-01-05").ids())
	assert.Contains(t, doMenuRequest(t, r, http.MethodGet, e.basePath, e.token, nil).Body.String(), `"reservations":[]`)

	last := e.book(t, jan(11, 22, 0))
	blocked := insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(6, 13, 0), jan(6, 14, 0))
	cancelled := e.book(t, jan(5, 10, 0))
	e.cancel(t, cancelled)
	first := e.book(t, jan(5, 0, 0))
	e.book(t, jan(4, 22, 59)) // the day before, although it ends at 23:59
	e.book(t, jan(12, 0, 0))  // 7 days later
	e.exec(t, `UPDATE reservations SET deleted_at = now() WHERE id = $1`, e.book(t, jan(7, 10, 0)))
	newAdminResvShop(t, e.db, "other").book(t, jan(7, 10, 0))

	l := e.list(t, r, "?from=2027-01-05")
	assert.Equal(t, []string{first, cancelled, blocked, last}, l.ids())
	assert.Equal(t, "2027-01-05", l.From)
	assert.Equal(t, []string{"confirmed", "cancelled", "confirmed", "confirmed"},
		[]string{l.Reservations[0].Status, l.Reservations[1].Status, l.Reservations[2].Status, l.Reservations[3].Status})

	b := l.Reservations[2]
	assert.Equal(t, "block 2027-01-06 13:00 14:00 スタッフ", strings.Join([]string{b.Kind, b.Date, b.StartTime, b.EndTime, b.StaffName}, " "))
	assert.Equal(t, []model.AdminReservationItem{}, b.Menus)
	for _, v := range []*string{b.NameKana, b.Phone, b.Email, b.ContactMethod, b.VisitType, b.CustomerID, b.TreatmentRecordID} {
		assert.Nil(t, v)
	}
}

func TestAdminReservations_FromParameter(t *testing.T) {
	e := newAdminResvEnv(t)
	id := e.book(t, jan(5, 0, 0))
	// 0:30 on January 5 in Japan is still January 4 in UTC
	r := e.router(time.Date(2027, 1, 4, 15, 30, 0, 0, time.UTC), false)
	l := e.list(t, r, "")
	assert.Equal(t, "2027-01-05", l.Today)
	assert.Equal(t, "2027-01-05", l.From)
	assert.Equal(t, []string{id}, l.ids())

	for _, from := range []string{"2027-02-30", "2027-1-5", "abc", ""} {
		w := doMenuRequest(t, r, http.MethodGet, e.basePath+"?from="+from, e.token, nil)
		assert.Equal(t, http.StatusBadRequest, w.Code, from)
		assert.JSONEq(t, `{"error":"invalid request","fields":["from"]}`, w.Body.String())
	}
}

func TestAdminReservations_Recent(t *testing.T) {
	e := newAdminResvEnv(t)
	want := []string{}
	for i := range 21 {
		id := e.book(t, jan(5, 0, 0).Add(time.Duration(i)*time.Hour))
		// the later the visit, the older the booking
		e.exec(t, `UPDATE reservations SET created_at = $2 WHERE id = $1`, id, jan(1, 0, 0).Add(-time.Duration(i)*time.Minute))
		want = append(want, id)
	}
	insertBookingReservation(t, e.db, e.tenantID, e.staffID, e.customerID, jan(8, 10, 0), jan(8, 11, 0))
	insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(9, 10, 0), jan(9, 11, 0))
	newAdminResvShop(t, e.db, "other").book(t, jan(7, 10, 0))

	l := e.list(t, e.router(jan(5, 9, 0), false), "/recent")
	assert.Equal(t, want[:20], l.ids())
	assert.Equal(t, "2027-01-05", l.Today)
}

func TestAdminReservations_Content(t *testing.T) {
	e := newAdminResvEnv(t)
	id := e.book(t, jan(5, 10, 0))
	e.exec(t, `UPDATE reservations SET total_price = 7700, is_nominated = true, request_note = E'1行目\n2行目', created_at = $2 WHERE id = $1`, id, jan(1, 8, 30))
	e.addItem(t, id, "後のメニュー", 2200, 30, jan(1, 0, 2))
	e.addItem(t, id, "先のメニュー", 5500, 60, jan(1, 0, 1))
	e.addItem(t, id, "消したメニュー", 9900, 90, jan(1, 0, 0))
	e.exec(t, `UPDATE reservation_items SET deleted_at = now() WHERE menu_name = '消したメニュー'`)
	other := e.book(t, jan(5, 12, 0))
	e.addItem(t, other, "別の予約のメニュー", 100, 60, jan(1, 0, 0))

	got := e.list(t, e.router(jan(5, 9, 0), false), "").Reservations[0]
	s := func(v string) *string { return &v }
	assert.Equal(t, model.AdminReservation{
		ID: id, Kind: "booking", Source: "web", Status: "confirmed", Version: 1,
		Date: "2027-01-05", StartTime: "10:00", EndTime: "11:00", StaffName: "スタッフ", IsNominated: true,
		NameKana: s("テスト タロウ"), Phone: s("09012345678"), Email: s("taro@example.com"),
		ContactMethod: s("email"), VisitType: s("first"), RequestNote: s("1行目\n2行目"),
		Menus:      []model.AdminReservationItem{{Name: "先のメニュー", Price: 5500, DurationMinutes: 60}, {Name: "後のメニュー", Price: 2200, DurationMinutes: 30}},
		TotalPrice: 7700, CreatedAt: "2027-01-01T08:30:00+09:00", CustomerID: s(e.customerID),
	}, got)
}

// The customer's current name and phone number are shown, also when the number was
// cleared. What was entered for the booking is used only without a customer.
func TestAdminReservations_EnteredContacts(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 9, 0), false)
	e.book(t, jan(5, 10, 0))
	shown := func() string {
		res := e.list(t, r, "").Reservations[0]
		if res.Phone == nil {
			return *res.NameKana
		}
		return *res.NameKana + "/" + *res.Phone
	}

	e.exec(t, `UPDATE customers SET name_kana = 'アタラシイ ナマエ', phone_number = NULL WHERE id = $1`, e.customerID)
	assert.Equal(t, "アタラシイ ナマエ", shown())
	e.exec(t, `UPDATE customers SET phone_number = '08011112222' WHERE id = $1`, e.customerID)
	assert.Equal(t, "アタラシイ ナマエ/08011112222", shown())
	e.exec(t, `UPDATE customers SET deleted_at = now() WHERE id = $1`, e.customerID)
	assert.Equal(t, "テスト タロウ/09012345678", shown())
}

func TestAdminReservations_MaskContacts(t *testing.T) {
	e := newAdminResvEnv(t)
	id := e.book(t, jan(5, 10, 0))
	otherID := insertFullCustomer(t, e.db, e.tenantID, "サトウ ハナコ", nil, sp("0312345678"), nil)
	insertWebBooking(t, e.db, e.tenantID, e.staffID, otherID, jan(5, 12, 0), jan(5, 13, 0), "サトウ ハナコ", "0312345678", "a@example.com", "other-customer")
	masked, plain := e.router(jan(5, 9, 0), true), e.router(jan(5, 9, 0), false)

	for _, path := range []string{"", "/recent"} {
		body := doMenuRequest(t, masked, http.MethodGet, e.basePath+path, e.token, nil).Body.String()
		for _, want := range []string{"090******78", "t***@example.com", "031*****78", "a***@example.com"} {
			assert.Contains(t, body, want)
		}
		for _, private := range []string{"09012345678", "taro@", "0312345678", `"a@`} {
			assert.NotContains(t, body, private)
		}
		body = doMenuRequest(t, plain, http.MethodGet, e.basePath+path, e.token, nil).Body.String()
		assert.Contains(t, body, "09012345678")
		assert.Contains(t, body, "taro@example.com")
	}
	for i, action := range []string{"complete", "reopen"} {
		body := e.post(t, masked, id, action, i+1).Body.String()
		assert.Contains(t, body, "090******78")
		assert.NotContains(t, body, "09012345678")
		assert.NotContains(t, body, "taro@")
	}
}

// ---------- 来店完了と取消 ----------

func TestAdminReservations_CompleteAndReopen(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 8, 0)) // still January 7 in UTC
	e.exec(t, `UPDATE reservations SET total_price = 7700 WHERE id = $1`, id)
	e.addItem(t, id, "後のメニュー", 2200, 30, jan(1, 0, 2))
	e.addItem(t, id, "先のメニュー", 5500, 60, jan(1, 0, 1))
	e.addItem(t, id, "消したメニュー", 9900, 90, jan(1, 0, 0))
	e.exec(t, `UPDATE reservation_items SET deleted_at = now() WHERE menu_name = '消したメニュー'`)

	// complete
	res := decodeAdminResv(t, e.post(t, r, id, "complete", 1))
	assert.Equal(t, "completed", res.Status)
	assert.Equal(t, 2, res.Version)
	assert.Len(t, res.Menus, 2)
	require.NotNil(t, res.TreatmentRecordID)
	first := *res.TreatmentRecordID

	var record string
	require.NoError(t, e.db.QueryRow(`SELECT concat_ws(' ', tenant_id, customer_id, staff_id, reservation_id, visited_on, total_price)
		FROM treatment_records WHERE id = $1`, first).Scan(&record))
	assert.Equal(t, strings.Join([]string{e.tenantID, e.customerID, e.staffID, id, "2027-01-08", "7700"}, " "), record)
	var items string
	require.NoError(t, e.db.QueryRow(`SELECT string_agg(concat_ws(' ', menu_name, price, duration_minutes, menu_id), ',' ORDER BY created_at, id)
		FROM treatment_record_items WHERE treatment_record_id = $1`, first).Scan(&items))
	assert.Equal(t, "先のメニュー 5500 60 "+e.menuID+",後のメニュー 2200 30 "+e.menuID, items)

	// the list shows the same
	assert.Equal(t, res, e.list(t, r, "").Reservations[0])

	// reopen
	res = decodeAdminResv(t, e.post(t, r, id, "reopen", 2))
	assert.Equal(t, "confirmed", res.Status)
	assert.Equal(t, 3, res.Version)
	assert.Nil(t, res.TreatmentRecordID)
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_record_items WHERE deleted_at IS NULL`))

	// complete again: a new record
	res = decodeAdminResv(t, e.post(t, r, id, "complete", 3))
	require.NotNil(t, res.TreatmentRecordID)
	assert.NotEqual(t, first, *res.TreatmentRecordID)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
	assert.Equal(t, 2, e.count(t, `SELECT count(*) FROM treatment_record_items WHERE deleted_at IS NULL`))
	assert.Equal(t, 2, e.count(t, `SELECT count(*) FROM treatment_records`), "the first record is kept as deleted")
}

// Reopening one reservation leaves the records of others alone.
func TestAdminReservations_ReopenOnlyOne(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	a, b := e.book(t, jan(8, 8, 0)), e.book(t, jan(8, 9, 0))
	e.addItem(t, a, "A", 1, 60, jan(1, 0, 0))
	e.addItem(t, b, "B", 1, 60, jan(1, 0, 0))
	decodeAdminResv(t, e.post(t, r, a, "complete", 1))
	decodeAdminResv(t, e.post(t, r, b, "complete", 1))
	decodeAdminResv(t, e.post(t, r, a, "reopen", 2))
	assert.Equal(t, "completed/2", e.state(t, b))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL AND reservation_id = $1`, b))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_items WHERE deleted_at IS NULL AND menu_name = 'B'`))
}

func TestAdminReservations_PressedTwice(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	e.addItem(t, id, "メニュー", 5500, 60, jan(1, 0, 0))

	for i, action := range []string{"complete", "reopen", "complete"} {
		results := make([]*httptest.ResponseRecorder, 5)
		var wg sync.WaitGroup
		for j := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[j] = e.post(t, r, id, action, i+1)
			}()
		}
		wg.Wait()
		assert.Equal(t, map[string]int{"200": 5}, countResults(results), action)
		// once more with the version the first screen still has
		assert.Equal(t, i+2, decodeAdminResv(t, e.post(t, r, id, action, i+1)).Version, action)
	}
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_items WHERE deleted_at IS NULL`))
}

func TestAdminReservations_Conflict(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	changed, cancelled, completed := e.book(t, jan(8, 8, 0)), e.book(t, jan(8, 9, 0)), e.book(t, jan(8, 10, 0))
	e.exec(t, `UPDATE reservations SET version = 2 WHERE id = $1`, changed)
	e.cancel(t, cancelled)
	decodeAdminResv(t, e.post(t, r, completed, "complete", 1))

	for _, tc := range []struct{ id, action, err, state string }{
		{changed, "complete", "version conflict", "confirmed/2"},
		{completed, "reopen", "version conflict", "completed/2"},
		{cancelled, "complete", "invalid status", "cancelled/1"},
		{cancelled, "reopen", "invalid status", "cancelled/1"},
	} {
		w := e.post(t, r, tc.id, tc.action, 1)
		assert.Equal(t, http.StatusConflict, w.Code, tc)
		assert.JSONEq(t, `{"error":"`+tc.err+`"}`, w.Body.String(), tc)
		assert.Equal(t, tc.state, e.state(t, tc.id), tc)
	}
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
}

func TestAdminReservations_NotFound(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	other := newAdminResvShop(t, e.db, "other").book(t, jan(8, 10, 0))
	deleted := e.book(t, jan(8, 10, 0))
	e.exec(t, `UPDATE reservations SET deleted_at = now() WHERE id = $1`, deleted)
	blocked := insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(8, 13, 0), jan(8, 14, 0))

	for _, id := range []string{other, deleted, blocked, "00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		for _, action := range []string{"complete", "reopen"} {
			w := e.post(t, r, id, action, 1)
			assert.Equal(t, http.StatusNotFound, w.Code, "%s %s", action, id)
			assert.JSONEq(t, `{"error":"not found"}`, w.Body.String())
		}
	}
	for _, id := range []string{other, deleted, blocked} {
		assert.Equal(t, "confirmed/1", e.state(t, id))
	}
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records`))
}

func TestAdminReservations_BrokenRequest(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	for body, fields := range map[string]string{
		`{}`: `["version"]`, `{"version":null}`: `["version"]`, `{"version":0}`: `["version"]`, `{"version":"1"}`: `["version"]`,
		`{"version":1.5}`: `["version"]`, `{"version":1,"status":"cancelled"}`: `[]`, `[1]`: `[]`, ``: `[]`,
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, e.basePath+"/"+id+"/complete", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: e.token})
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code, body)
		assert.JSONEq(t, `{"error":"invalid request","fields":`+fields+`}`, w.Body.String(), body)
	}
	assert.Equal(t, "confirmed/1", e.state(t, id))
}

func TestAdminReservations_Auth(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	stranger := newAdminResvShop(t, e.db, "other").token

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodGet, "/recent"},
		{http.MethodPost, "/" + id + "/complete"}, {http.MethodPost, "/" + id + "/reopen"},
	} {
		body := map[string]any{"version": 1}
		assert.Equal(t, http.StatusUnauthorized, doMenuRequest(t, r, tc.method, e.basePath+tc.path, "", body).Code, tc)
		assert.Equal(t, http.StatusNotFound, doMenuRequest(t, r, tc.method, e.basePath+tc.path, stranger, body).Code, tc)
	}
	assert.Equal(t, "confirmed/1", e.state(t, id))
}

// A failure at the last step leaves nothing behind, and neither the response nor
// the log shows who the customer is.
func TestAdminReservations_RollbackOnFailure(t *testing.T) {
	e := newAdminResvEnv(t)
	id := e.book(t, jan(8, 10, 0))
	e.exec(t, `UPDATE reservations SET request_note = 'ひみつの要望' WHERE id = $1`, id)
	e.addItem(t, id, "メニュー", 5500, 60, jan(1, 0, 0))
	e.exec(t, `
		CREATE FUNCTION fail_item() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'failed for テスト タロウ 09012345678 taro@example.com ひみつの要望'; END $$;
		CREATE TRIGGER fail_item BEFORE INSERT ON treatment_record_items FOR EACH ROW EXECUTE FUNCTION fail_item()`)

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	w := e.post(t, e.router(jan(8, 12, 0), false), id, "complete", 1)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal error"}`, w.Body.String())
	assert.Contains(t, logged.String(), "SQLSTATE P0001")
	for _, private := range []string{"テスト", "09012345678", "taro", "ひみつ"} {
		assert.NotContains(t, logged.String(), private)
	}
	assert.Equal(t, "confirmed/1", e.state(t, id))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records`))
}
