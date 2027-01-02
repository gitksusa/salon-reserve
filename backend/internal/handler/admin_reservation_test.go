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
	idemSeq                     int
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
	admin.GET("/reservations/schedule", h.GetSchedule)
	admin.PUT("/reservations/:reservationId/draft", h.SaveDraft)
	admin.POST("/reservations/:reservationId/complete", h.CompleteReservation)
	admin.POST("/reservations/:reservationId/reopen", h.ReopenReservation)
	return r
}

type adminResvList struct {
	Now          string                   `json:"now"`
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

// post sends "reopen".
func (e *adminResvEnv) post(t *testing.T, r *gin.Engine, id, action string, version int) *httptest.ResponseRecorder {
	t.Helper()
	return doMenuRequest(t, r, http.MethodPost, e.basePath+"/"+id+"/"+action, e.token, map[string]any{"version": version})
}

// nextKey returns a fresh idempotency key for this env.
func (e *adminResvEnv) nextKey() string {
	e.idemSeq++
	return fmt.Sprintf("00000000-0000-0000-0000-%012d", e.idemSeq)
}

// complete sends a complete request with a fresh key. The content and the item have the
// name of the reservation, so that records can be told apart.
func (e *adminResvEnv) complete(t *testing.T, r *gin.Engine, id string, version int) *httptest.ResponseRecorder {
	t.Helper()
	return e.completeWithKey(t, r, id, version, e.nextKey(), e.recordOf(id))
}

func (e *adminResvEnv) recordOf(id string) map[string]any {
	return map[string]any{
		"content": "内容 " + id,
		"items":   []any{map[string]any{"menuId": e.menuID, "name": "内訳 " + id, "price": 5500, "durationMinutes": 60}},
	}
}

// savedRecord returns the content and the items of the record that is in use.
func (e *adminResvEnv) savedRecord(t *testing.T, id string) string {
	t.Helper()
	var saved string
	require.NoError(t, e.db.QueryRow(`
		SELECT concat_ws('/', t.content, string_agg(i.menu_name || ' ' || i.price, ',' ORDER BY i.created_at, i.id))
		FROM treatment_records t
		LEFT JOIN treatment_record_items i ON i.treatment_record_id = t.id AND i.deleted_at IS NULL
		WHERE t.reservation_id = $1 AND t.deleted_at IS NULL
		GROUP BY t.id
	`, id).Scan(&saved))
	return saved
}

// completeWithKey sends a complete request with a specific idempotency key. extras overrides body fields.
func (e *adminResvEnv) completeWithKey(t *testing.T, r *gin.Engine, id string, version int, key string, extras map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{
		"version":        version,
		"idempotencyKey": key,
		"staffId":        e.staffID,
		"counselingNote": "",
		"items":          []any{},
	}
	for k, v := range extras {
		body[k] = v
	}
	return doMenuRequest(t, r, http.MethodPost, e.basePath+"/"+id+"/complete", e.token, body)
}

// savedDraft returns the content and the key that are saved for the reservation.
func (e *adminResvEnv) savedDraft(t *testing.T, id string) string {
	t.Helper()
	var saved string
	require.NoError(t, e.db.QueryRow(
		`SELECT body::text || idempotency_key FROM treatment_record_drafts WHERE reservation_id = $1`, id).Scan(&saved))
	return saved
}

// saveDraft sends a PUT draft request.
func (e *adminResvEnv) saveDraft(t *testing.T, r *gin.Engine, id string, version int, key string, extras map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{
		"version":        version,
		"idempotencyKey": key,
		"staffId":        e.staffID,
		"counselingNote": "",
		"items":          []any{},
	}
	for k, v := range extras {
		body[k] = v
	}
	return doMenuRequest(t, r, http.MethodPut, e.basePath+"/"+id+"/draft", e.token, body)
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
	e.addItem(t, want[0], "メニュー", 5500, 60, jan(1, 0, 0))
	insertBookingReservation(t, e.db, e.tenantID, e.staffID, e.customerID, jan(8, 10, 0), jan(8, 11, 0))
	insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(9, 10, 0), jan(9, 11, 0))
	newAdminResvShop(t, e.db, "other").book(t, jan(7, 10, 0))

	l := e.list(t, e.router(jan(5, 9, 0), false), "/recent")
	assert.Equal(t, want[:20], l.ids())
	assert.Equal(t, "2027-01-05", l.Today)
	assert.Equal(t, e.staffID, l.Reservations[0].StaffID)
	assert.Equal(t, &e.menuID, l.Reservations[0].Menus[0].MenuID)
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
		Date: "2027-01-05", StartTime: "10:00", EndTime: "11:00",
		StaffID: e.staffID, StaffName: "スタッフ", IsNominated: true,
		NameKana: s("テスト タロウ"), Phone: s("09012345678"), Email: s("taro@example.com"),
		ContactMethod: s("email"), VisitType: s("first"), RequestNote: s("1行目\n2行目"),
		Menus: []model.AdminReservationItem{
			{MenuID: &e.menuID, Name: "先のメニュー", Price: 5500, DurationMinutes: 60},
			{MenuID: &e.menuID, Name: "後のメニュー", Price: 2200, DurationMinutes: 30},
		},
		TotalPrice: 7700, CreatedAt: "2027-01-01T08:30:00+09:00", CustomerID: s(e.customerID),
		CounselingNotes: []model.CounselingNoteEntry{},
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
	body := e.completeWithKey(t, masked, id, 1, e.nextKey(), nil).Body.String()
	assert.Contains(t, body, "090******78")
	assert.NotContains(t, body, "09012345678")
	assert.NotContains(t, body, "taro@")
	body = e.post(t, masked, id, "reopen", 2).Body.String()
	assert.Contains(t, body, "090******78")
	assert.NotContains(t, body, "09012345678")
	assert.NotContains(t, body, "taro@")
}

// ---------- 来店完了と取消 ----------

func TestAdminReservations_CompleteAndReopen(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 8, 0)) // still January 7 in UTC; Japan date is January 8
	e.exec(t, `UPDATE reservations SET total_price = 9900 WHERE id = $1`, id)
	e.addItem(t, id, "後のメニュー", 2200, 30, jan(1, 0, 2))
	e.addItem(t, id, "先のメニュー", 5500, 60, jan(1, 0, 1))
	e.addItem(t, id, "消したメニュー", 9900, 90, jan(1, 0, 0))
	e.exec(t, `UPDATE reservation_items SET deleted_at = now() WHERE menu_name = '消したメニュー'`)
	staff2ID := insertActiveStaff(t, e.db, e.tenantID, "スタッフ2")
	menu2ID := insertMenuRow2(t, e.db, e.tenantID, "カラー", 3300, 45, true)

	// complete with specific body — record uses sent values, reservation stays unchanged
	key1 := e.nextKey()
	res := decodeAdminResv(t, e.completeWithKey(t, r, id, 1, key1, map[string]any{
		"staffId":    staff2ID,
		"totalPrice": 7700,
		"content":    "施術内容",
		"note":       "メモ",
		"items": []any{
			map[string]any{"menuId": menu2ID, "name": "カラー", "price": 3300, "durationMinutes": 45},
			map[string]any{"menuId": nil, "name": "追加パーツ", "price": 4400, "durationMinutes": nil},
		},
	}))
	assert.Equal(t, "completed", res.Status)
	assert.Equal(t, 2, res.Version)
	assert.Len(t, res.Menus, 2)
	require.NotNil(t, res.TreatmentRecordID)
	first := *res.TreatmentRecordID

	// record was created with the sent data, not the reservation data
	var recRow string
	require.NoError(t, e.db.QueryRow(
		`SELECT concat_ws(' ', staff_id, total_price, content, note) FROM treatment_records WHERE id = $1`, first,
	).Scan(&recRow))
	assert.Equal(t, staff2ID+" 7700 施術内容 メモ", recRow)

	// visited_on is the Japan date of the reservation
	var visitedOn string
	require.NoError(t, e.db.QueryRow(`SELECT to_char(visited_on, 'YYYY-MM-DD') FROM treatment_records WHERE id = $1`, first).Scan(&visitedOn))
	assert.Equal(t, "2027-01-08", visitedOn)

	// items are in sent order with sent menuId
	var recItems string
	require.NoError(t, e.db.QueryRow(
		`SELECT string_agg(menu_name || ':' || COALESCE(menu_id::text,'null') || ':' || COALESCE(duration_minutes::text,'null'), ',' ORDER BY created_at, id)
		FROM treatment_record_items WHERE treatment_record_id = $1`, first,
	).Scan(&recItems))
	assert.Equal(t, "カラー:"+menu2ID+":45,追加パーツ:null:null", recItems)

	// reservation price and items are unchanged
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM reservations WHERE id = $1 AND total_price = 9900 AND staff_id = $2`, id, e.staffID))
	var origItems string
	require.NoError(t, e.db.QueryRow(
		`SELECT string_agg(menu_name, ',' ORDER BY created_at, id) FROM reservation_items WHERE reservation_id = $1 AND deleted_at IS NULL`, id,
	).Scan(&origItems))
	assert.Equal(t, "先のメニュー,後のメニュー", origItems)

	// staffId and menus[].menuId appear in the list response
	listed := e.list(t, r, "").Reservations[0]
	assert.Equal(t, e.staffID, listed.StaffID)
	assert.Equal(t, &e.menuID, listed.Menus[0].MenuID)

	// the full list item matches the complete response
	assert.Equal(t, res, listed)

	// same key → 200, record count unchanged
	res2 := decodeAdminResv(t, e.completeWithKey(t, r, id, 1, key1, nil))
	assert.Equal(t, res, res2)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))

	// reopen
	res = decodeAdminResv(t, e.post(t, r, id, "reopen", 2))
	assert.Equal(t, "confirmed", res.Status)
	assert.Equal(t, 3, res.Version)
	assert.Nil(t, res.TreatmentRecordID)
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_record_items WHERE deleted_at IS NULL`))

	// the first request once more, after it was undone
	for _, version := range []int{1, 3} {
		w := e.completeWithKey(t, r, id, version, key1, nil)
		assert.Equal(t, http.StatusConflict, w.Code, version)
	}
	assert.Equal(t, "confirmed/3", e.state(t, id))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records`))

	// complete again: a new record
	res = decodeAdminResv(t, e.complete(t, r, id, 3))
	require.NotNil(t, res.TreatmentRecordID)
	assert.NotEqual(t, first, *res.TreatmentRecordID)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
	assert.Equal(t, "内容 "+id+"/内訳 "+id+" 5500", e.savedRecord(t, id))
	assert.Equal(t, 2, e.count(t, `SELECT count(*) FROM treatment_records`), "first record kept as deleted")
}

// Reopening one reservation leaves the records of others alone.
func TestAdminReservations_ReopenOnlyOne(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	a, b := e.book(t, jan(8, 8, 0)), e.book(t, jan(8, 9, 0))
	e.addItem(t, a, "A", 1, 60, jan(1, 0, 0))
	e.addItem(t, b, "B", 1, 60, jan(1, 0, 0))
	decodeAdminResv(t, e.complete(t, r, a, 1))
	decodeAdminResv(t, e.complete(t, r, b, 1))
	decodeAdminResv(t, e.post(t, r, a, "reopen", 2))
	assert.Equal(t, "completed/2", e.state(t, b))
	assert.Equal(t, "内容 "+b+"/内訳 "+b+" 5500", e.savedRecord(t, b))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_items WHERE deleted_at IS NULL`))
}

func TestAdminReservations_PressedTwice(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	e.addItem(t, id, "メニュー", 5500, 60, jan(1, 0, 0))

	for i, action := range []string{"complete", "reopen", "complete"} {
		results := make([]*httptest.ResponseRecorder, 5)
		var wg sync.WaitGroup
		key := e.nextKey() // all concurrent sends use the same key
		for j := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if action == "complete" {
					results[j] = e.completeWithKey(t, r, id, i+1, key, e.recordOf(id))
				} else {
					results[j] = e.post(t, r, id, action, i+1)
				}
			}()
		}
		wg.Wait()
		assert.Equal(t, map[string]int{"200": 5}, countResults(results), action)
		// once more with the version the first screen still has
		var w *httptest.ResponseRecorder
		if action == "complete" {
			w = e.completeWithKey(t, r, id, i+1, key, e.recordOf(id))
		} else {
			w = e.post(t, r, id, action, i+1)
		}
		assert.Equal(t, i+2, decodeAdminResv(t, w).Version, action)
	}
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
	assert.Equal(t, "内容 "+id+"/内訳 "+id+" 5500", e.savedRecord(t, id))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_items WHERE deleted_at IS NULL`))
}

func TestAdminReservations_Conflict(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	changed, cancelled, completed := e.book(t, jan(8, 8, 0)), e.book(t, jan(8, 9, 0)), e.book(t, jan(8, 10, 0))
	e.exec(t, `UPDATE reservations SET version = 2 WHERE id = $1`, changed)
	e.cancel(t, cancelled)
	key1 := e.nextKey()
	decodeAdminResv(t, e.completeWithKey(t, r, completed, 1, key1, nil))

	for _, tc := range []struct{ id, action, err, state string }{
		{changed, "complete", "version conflict", "confirmed/2"},
		{completed, "reopen", "version conflict", "completed/2"},
		{cancelled, "complete", "invalid status", "cancelled/1"},
		{cancelled, "reopen", "invalid status", "cancelled/1"},
	} {
		var w *httptest.ResponseRecorder
		if tc.action == "complete" {
			w = e.completeWithKey(t, r, tc.id, 1, e.nextKey(), nil)
		} else {
			w = e.post(t, r, tc.id, tc.action, 1)
		}
		assert.Equal(t, http.StatusConflict, w.Code, tc)
		assert.JSONEq(t, `{"error":"`+tc.err+`"}`, w.Body.String(), tc)
		assert.Equal(t, tc.state, e.state(t, tc.id), tc)
	}

	// different key after already completed → 409 invalid status, record unchanged
	w := e.completeWithKey(t, r, completed, 1, e.nextKey(), nil)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"invalid status"}`, w.Body.String())
	assert.Equal(t, "completed/2", e.state(t, completed))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))

	// after reopen, old key + old version → 409 version conflict
	decodeAdminResv(t, e.post(t, r, completed, "reopen", 2))
	w = e.completeWithKey(t, r, completed, 1, key1, nil) // old version=1, old key
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "confirmed/3", e.state(t, completed))
}

func TestAdminReservations_NotFound(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	other := newAdminResvShop(t, e.db, "other").book(t, jan(8, 10, 0))
	deleted := e.book(t, jan(8, 10, 0))
	e.exec(t, `UPDATE reservations SET deleted_at = now() WHERE id = $1`, deleted)
	blocked := insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(8, 13, 0), jan(8, 14, 0))

	for _, id := range []string{other, deleted, blocked, "00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		w := e.complete(t, r, id, 1)
		assert.Equal(t, http.StatusNotFound, w.Code, "complete %s", id)
		assert.JSONEq(t, `{"error":"not found"}`, w.Body.String())
		w = e.post(t, r, id, "reopen", 1)
		assert.Equal(t, http.StatusNotFound, w.Code, "reopen %s", id)
		assert.JSONEq(t, `{"error":"not found"}`, w.Body.String())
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
	validKey := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	validStaff := e.staffID
	// body → expected fields in the error
	cases := map[string]string{
		`{}`:               `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":null}`: `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":0}`:    `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":"1"}`:  `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":1.5}`:  `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":1,"idempotencyKey":"` + validKey + `","staffId":"` + validStaff + `"}`:                                          `["counselingNote","items"]`,
		`{"version":1,"idempotencyKey":"not-a-uuid","staffId":"` + validStaff + `","items":[],"counselingNote":""}`:                 `["idempotencyKey"]`,
		`{"version":1,"idempotencyKey":"` + validKey + `","staffId":"x","items":[],"counselingNote":""}`:                            `["staffId"]`,
		`{"version":1,"idempotencyKey":"` + validKey + `","staffId":"` + validStaff + `","items":[],"counselingNote":"","extra":1}`: `[]`,
		`[1]`: `[]`,
		``:    `[]`,
	}
	for body, fields := range cases {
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

	completeBody := map[string]any{
		"version": 1, "idempotencyKey": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		"staffId": e.staffID, "items": []any{},
	}
	for _, tc := range []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodGet, "", nil},
		{http.MethodGet, "/recent", nil},
		{http.MethodGet, "/schedule", nil},
		{http.MethodPost, "/" + id + "/complete", completeBody},
		{http.MethodPost, "/" + id + "/reopen", map[string]any{"version": 1}},
	} {
		assert.Equal(t, http.StatusUnauthorized, doMenuRequest(t, r, tc.method, e.basePath+tc.path, "", tc.body).Code, tc)
		assert.Equal(t, http.StatusNotFound, doMenuRequest(t, r, tc.method, e.basePath+tc.path, stranger, tc.body).Code, tc)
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

	// send an item so the trigger fires
	w := e.completeWithKey(t, e.router(jan(8, 12, 0), false), id, 1, e.nextKey(), map[string]any{
		"items": []any{map[string]any{"name": "テスト", "price": 1000}},
	})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal error"}`, w.Body.String())
	assert.Contains(t, logged.String(), "SQLSTATE P0001")
	for _, private := range []string{"テスト", "09012345678", "taro", "ひみつ"} {
		assert.NotContains(t, logged.String(), private)
	}
	assert.Equal(t, "confirmed/1", e.state(t, id))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records`))
}

// Two concurrent complete requests with different keys: one succeeds, one gets 409.
func TestAdminReservations_ConcurrentComplete(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	names := []string{"先", "後"}
	keys := []string{e.nextKey(), e.nextKey()}
	results := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = e.completeWithKey(t, r, id, 1, keys[i], e.recordOf(name))
		}()
	}
	wg.Wait()

	counts := countResults(results)
	assert.Equal(t, map[string]int{"200": 1, "409 invalid status": 1}, counts)
	// the record is the whole of the request that succeeded
	saved := names[0]
	if results[1].Code == http.StatusOK {
		saved = names[1]
	}
	assert.Equal(t, "内容 "+saved+"/内訳 "+saved+" 5500", e.savedRecord(t, id))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_items`))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE deleted_at IS NULL`))
}

// A visit that was completed before the key was saved is not overwritten.
func TestAdminReservations_CompletedWithoutKey(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	decodeAdminResv(t, e.complete(t, r, id, 1))
	e.exec(t, `UPDATE treatment_records SET idempotency_key = NULL, content = '先の記録' WHERE reservation_id = $1`, id)

	w := e.completeWithKey(t, r, id, 1, e.nextKey(), map[string]any{"content": "後の記録"})
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"invalid status"}`, w.Body.String())
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE content = '先の記録' AND deleted_at IS NULL`))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records`))
}

// The key of another reservation is not accepted.
func TestAdminReservations_KeyOfAnotherReservation(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	a, b := e.book(t, jan(8, 10, 0)), e.book(t, jan(8, 11, 0))
	key := e.nextKey()
	decodeAdminResv(t, e.completeWithKey(t, r, a, 1, key, e.recordOf(a)))

	w := e.completeWithKey(t, r, b, 1, key, e.recordOf(b))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"invalid status"}`, w.Body.String())
	assert.Equal(t, "confirmed/1", e.state(t, b))
	assert.Equal(t, "内容 "+a+"/内訳 "+a+" 5500", e.savedRecord(t, a))
}

// Other tenant's staff or menu IDs are rejected; reservation stays confirmed.
func TestAdminReservations_CrossTenant(t *testing.T) {
	e := newAdminResvEnv(t)
	other := newAdminResvShop(t, e.db, "cross-other")
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	w := e.completeWithKey(t, r, id, 1, e.nextKey(), map[string]any{"staffId": other.staffID})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error":"invalid request","fields":["staffId"]}`, w.Body.String())
	assert.Equal(t, "confirmed/1", e.state(t, id))

	w = e.completeWithKey(t, r, id, 1, e.nextKey(), map[string]any{
		"items": []any{map[string]any{"menuId": other.menuID, "name": "X", "price": 100}},
	})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error":"invalid request","fields":["items"]}`, w.Body.String())
	assert.Equal(t, "confirmed/1", e.state(t, id))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records`))
}

// ---------- 一時保存 ----------

func TestAdminReservations_Draft(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	menu2ID := insertMenuRow2(t, e.db, e.tenantID, "カラー", 3300, 45, true)
	// an earlier visit, so that the counts are not just 0
	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2026-12-01", nil)
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	customers := func() string {
		w := doSearch(t, cr, "shop", e.token, map[string]any{"query": "", "page": 1})
		require.Equal(t, http.StatusOK, w.Code)
		return w.Body.String()
	}
	before := customers()
	assert.Contains(t, before, `"visitCount":1`)
	assert.Contains(t, before, `"lastVisitedOn":"2026-12-01"`)

	// save draft with all content fields
	key1 := e.nextKey()
	res := decodeAdminResv(t, e.saveDraft(t, r, id, 1, key1, map[string]any{
		"totalPrice":     7700,
		"content":        "施術内容",
		"note":           "メモ",
		"counselingNote": "問診内容",
		"items":          []any{map[string]any{"menuId": menu2ID, "name": "カラー", "price": 3300, "durationMinutes": 45}},
	}))
	assert.Equal(t, "confirmed", res.Status)
	assert.Equal(t, 2, res.Version)
	assert.Nil(t, res.TreatmentRecordID)
	require.NotNil(t, res.Draft)
	assert.Equal(t, e.staffID, res.Draft.StaffID)
	assert.Equal(t, "スタッフ", res.Draft.StaffName)
	require.NotNil(t, res.Draft.TotalPrice)
	assert.Equal(t, 7700, *res.Draft.TotalPrice)
	require.NotNil(t, res.Draft.Content)
	assert.Equal(t, "施術内容", *res.Draft.Content)
	require.NotNil(t, res.Draft.Note)
	assert.Equal(t, "メモ", *res.Draft.Note)
	require.NotNil(t, res.Draft.CounselingNote)
	assert.Equal(t, "問診内容", *res.Draft.CounselingNote)
	assert.Equal(t, []model.TreatmentRecordItemInput{
		{MenuID: &menu2ID, Name: "カラー", Price: 3300, DurationMinutes: ip(45)},
	}, res.Draft.Items)
	// treatment records not created; visit count and last visit unchanged
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records WHERE reservation_id IS NOT NULL`))
	assert.Equal(t, before, customers())

	// second draft replaces first; row count stays 1
	key2 := e.nextKey()
	res2 := decodeAdminResv(t, e.saveDraft(t, r, id, 2, key2, map[string]any{"note": "新しいメモ"}))
	assert.Equal(t, 3, res2.Version)
	require.NotNil(t, res2.Draft)
	require.NotNil(t, res2.Draft.Note)
	assert.Equal(t, "新しいメモ", *res2.Draft.Note)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))

	// complete with old version → 409, draft stays
	w := e.completeWithKey(t, r, id, 1, e.nextKey(), nil)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))

	// complete → draft deleted; draft is null
	decodeAdminResv(t, e.completeWithKey(t, r, id, 3, e.nextKey(), nil))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))
	assert.Nil(t, e.list(t, r, "").Reservations[0].Draft)

	// old-API scenario: leftover draft on completed reservation → draft is null
	e.exec(t, `INSERT INTO treatment_record_drafts (tenant_id, reservation_id, body, idempotency_key)
		VALUES ($1, $2, '{}', $3)`, e.tenantID, id, e.nextKey())
	completedRes := e.list(t, r, "").Reservations[0]
	assert.Nil(t, completedRes.Draft, "completed reservation has no draft")

	// reopen → leftover draft also deleted
	decodeAdminResv(t, e.post(t, r, id, "reopen", completedRes.Version))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))
}

// Idempotency, version, and retry semantics for draft save.
func TestAdminReservations_DraftIdempotency(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	// save first draft
	key1 := e.nextKey()
	body1 := map[string]any{"note": "メモ"}
	res1 := decodeAdminResv(t, e.saveDraft(t, r, id, 1, key1, body1))
	assert.Equal(t, 2, res1.Version)

	// same key + same body → 200, version does not advance
	res1b := decodeAdminResv(t, e.saveDraft(t, r, id, 1, key1, body1))
	assert.Equal(t, res1, res1b)

	// same key + different body → 409, draft unchanged
	w := e.saveDraft(t, r, id, 1, key1, map[string]any{"note": "違う"})
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"version conflict"}`, w.Body.String())
	assert.Equal(t, res1, e.list(t, r, "").Reservations[0])

	// after someone else replaces the draft: old key + old version → 409
	key2 := e.nextKey()
	body2 := map[string]any{"note": "ほかの人"}
	decodeAdminResv(t, e.saveDraft(t, r, id, 2, key2, body2))
	saved := e.savedDraft(t, id)
	w = e.saveDraft(t, r, id, 1, key1, body1) // old key, old version
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, saved, e.savedDraft(t, id))

	// old version + different key → 409, draft unchanged
	w = e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"note": "古い画面"})
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, saved, e.savedDraft(t, id))
	assert.Equal(t, "confirmed/3", e.state(t, id))
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))
}

// Completing or reopening when there is an unread draft causes a 409.
func TestAdminReservations_DraftBlocksComplete(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"note": "先の人"}) // version becomes 2
	saved := e.savedDraft(t, id)

	// complete with the version before the draft → 409, draft stays
	w := e.completeWithKey(t, r, id, 1, e.nextKey(), nil)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"version conflict"}`, w.Body.String())
	assert.Equal(t, "confirmed/2", e.state(t, id))
	assert.Equal(t, saved, e.savedDraft(t, id))
}

// A failure after the draft was deleted brings it back.
func TestAdminReservations_DraftRollbackOnFailure(t *testing.T) {
	e := newAdminResvEnv(t)
	id := e.book(t, jan(8, 10, 0))
	r := e.router(jan(8, 12, 0), false)

	e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"note": "下書き"}) // version = 2
	saved := e.savedDraft(t, id)

	// The update of the reservation comes last. It fails only when the draft is already gone.
	e.exec(t, `
		CREATE FUNCTION fail_after_draft() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN
				IF NOT EXISTS (SELECT 1 FROM treatment_record_drafts) THEN RAISE EXCEPTION 'forced failure'; END IF;
				RETURN NEW;
			END $$;
		CREATE TRIGGER fail_after_draft BEFORE UPDATE ON reservations FOR EACH ROW EXECUTE FUNCTION fail_after_draft()`)

	w := e.completeWithKey(t, r, id, 2, e.nextKey(), map[string]any{
		"items": []any{map[string]any{"name": "テスト", "price": 1000}},
	})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	// draft and reservation unchanged
	assert.Equal(t, "confirmed/2", e.state(t, id))
	assert.Equal(t, saved, e.savedDraft(t, id))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_records`))
}

// Draft is not allowed for completed, cancelled, blocked, or other-tenant reservations.
func TestAdminReservations_DraftNotAllowed(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	completed := e.book(t, jan(8, 9, 0))
	cancelled := e.book(t, jan(8, 10, 0))
	blocked := insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(8, 13, 0), jan(8, 14, 0))
	other := newAdminResvShop(t, e.db, "draft-other").book(t, jan(8, 11, 0))

	decodeAdminResv(t, e.complete(t, r, completed, 1))
	e.cancel(t, cancelled)

	for _, id := range []string{completed, cancelled} {
		w := e.saveDraft(t, r, id, 2, e.nextKey(), nil)
		assert.Equal(t, http.StatusConflict, w.Code, id)
		assert.JSONEq(t, `{"error":"invalid status"}`, w.Body.String(), id)
	}
	for _, id := range []string{blocked, other, "00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		w := e.saveDraft(t, r, id, 1, e.nextKey(), nil)
		assert.Equal(t, http.StatusNotFound, w.Code, id)
	}
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))
}

// Other tenant's staff or menu IDs are rejected for draft.
func TestAdminReservations_DraftCrossTenant(t *testing.T) {
	e := newAdminResvEnv(t)
	other := newAdminResvShop(t, e.db, "draft-cross")
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	w := e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"staffId": other.staffID})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error":"invalid request","fields":["staffId"]}`, w.Body.String())

	w = e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{
		"items": []any{map[string]any{"menuId": other.menuID, "name": "X", "price": 100}},
	})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error":"invalid request","fields":["items"]}`, w.Body.String())
	assert.Equal(t, "confirmed/1", e.state(t, id))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))
}

func TestAdminReservations_DraftValidation(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	validKey := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	validStaff := e.staffID
	cases := map[string]string{
		`{}`:               `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":null}`: `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":0}`:    `["version","idempotencyKey","staffId","counselingNote","items"]`,
		`{"version":1,"idempotencyKey":"` + validKey + `","staffId":"` + validStaff + `"}`:                                          `["counselingNote","items"]`,
		`{"version":1,"idempotencyKey":"not-a-uuid","staffId":"` + validStaff + `","items":[],"counselingNote":""}`:                 `["idempotencyKey"]`,
		`{"version":1,"idempotencyKey":"` + validKey + `","staffId":"x","items":[],"counselingNote":""}`:                            `["staffId"]`,
		`{"version":1,"idempotencyKey":"` + validKey + `","staffId":"` + validStaff + `","items":[],"counselingNote":"","extra":1}`: `[]`,
		`[1]`: `[]`,
		``:    `[]`,
	}
	for body, fields := range cases {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, e.basePath+"/"+id+"/draft", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: e.token})
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code, body)
		assert.JSONEq(t, `{"error":"invalid request","fields":`+fields+`}`, w.Body.String(), body)
	}
	assert.Equal(t, "confirmed/1", e.state(t, id))

	// auth: no login → 401, other tenant → 404
	stranger := newAdminResvShop(t, e.db, "draft-auth-other").token
	draftBody := map[string]any{
		"version": 1, "idempotencyKey": validKey,
		"staffId": validStaff, "items": []any{}, "counselingNote": "",
	}
	assert.Equal(t, http.StatusUnauthorized, doMenuRequest(t, r, http.MethodPut, e.basePath+"/"+id+"/draft", "", draftBody).Code)
	assert.Equal(t, http.StatusNotFound, doMenuRequest(t, r, http.MethodPut, e.basePath+"/"+id+"/draft", stranger, draftBody).Code)
	assert.Equal(t, "confirmed/1", e.state(t, id))
}

func TestAdminReservations_DraftLargestBody(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	items := make([]any, 20)
	for i := range items {
		items[i] = map[string]any{"menuId": e.menuID, "name": strings.Repeat("💅", 49) + string(rune('A'+i)), "price": 1_000_000, "durationMinutes": 600}
	}
	long := strings.Repeat("💅", 2000)
	res := decodeAdminResv(t, e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{
		"content": long, "note": long, "counselingNote": long, "items": items,
	}))
	require.NotNil(t, res.Draft)
	assert.Equal(t, long, *res.Draft.Content)
	assert.Equal(t, long, *res.Draft.Note)
	assert.Equal(t, long, *res.Draft.CounselingNote)
	assert.Len(t, res.Draft.Items, 20)
}

// Concurrent draft with same version and different keys: one succeeds, one gets 409.
func TestAdminReservations_DraftConcurrent(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	// same key + same body concurrent → both 200, version advances only once
	key1 := e.nextKey()
	body1 := map[string]any{"note": "同じ"}
	results := make([]*httptest.ResponseRecorder, 5)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = e.saveDraft(t, r, id, 1, key1, body1)
		}()
	}
	wg.Wait()
	assert.Equal(t, map[string]int{"200": 5}, countResults(results))
	version := decodeAdminResv(t, results[0]).Version
	for _, w := range results {
		assert.Equal(t, version, decodeAdminResv(t, w).Version)
	}

	// same version + different keys: one 200, one 409; winner's body is saved
	key2, key3 := e.nextKey(), e.nextKey()
	body2 := map[string]any{"note": "先"}
	body3 := map[string]any{"note": "後"}
	var r2, r3 *httptest.ResponseRecorder
	var wg2 sync.WaitGroup
	wg2.Add(2)
	go func() { defer wg2.Done(); r2 = e.saveDraft(t, r, id, version, key2, body2) }()
	go func() { defer wg2.Done(); r3 = e.saveDraft(t, r, id, version, key3, body3) }()
	wg2.Wait()
	assert.Equal(t, map[string]int{"200": 1, "409 version conflict": 1}, countResults([]*httptest.ResponseRecorder{r2, r3}))
	winner := "先"
	if r3.Code == http.StatusOK {
		winner = "後"
	}
	saved := e.list(t, r, "").Reservations[0]
	require.NotNil(t, saved.Draft)
	require.NotNil(t, saved.Draft.Note)
	assert.Equal(t, winner, *saved.Draft.Note)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))
}

// draft appears in list, recent, and customer upcoming; staffName returned even
// after the staff member is deactivated or deleted.
func TestAdminReservations_DraftInList(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))

	staff2ID := insertActiveStaff(t, e.db, e.tenantID, "スタッフ2")
	e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"staffId": staff2ID, "note": "メモ"})

	checkDraft := func(res model.AdminReservation) {
		t.Helper()
		require.NotNil(t, res.Draft, "draft must be present")
		assert.Equal(t, staff2ID, res.Draft.StaffID)
		assert.Equal(t, "スタッフ2", res.Draft.StaffName)
		require.NotNil(t, res.Draft.Note)
		assert.Equal(t, "メモ", *res.Draft.Note)
	}

	checkDraft(e.list(t, r, "").Reservations[0])
	checkDraft(e.list(t, r, "/recent").Reservations[0])
	cr := newCustomerRouter(t, e, jan(8, 9, 0), false) // before the booking ends so it appears in upcoming
	detail := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID))
	require.Len(t, detail.Upcoming, 1)
	checkDraft(detail.Upcoming[0])

	// deactivate staff2 → staffName still returned
	e.exec(t, `UPDATE staff SET is_active = false WHERE id = $1`, staff2ID)
	checkDraft(e.list(t, r, "").Reservations[0])

	// delete staff2 → staffName still returned
	e.exec(t, `UPDATE staff SET deleted_at = now() WHERE id = $1`, staff2ID)
	checkDraft(e.list(t, r, "").Reservations[0])
}

// DEMO_MODE masks phone/email in the draft response (first save and retry).
func TestAdminReservations_DraftMask(t *testing.T) {
	e := newAdminResvEnv(t)
	id := e.book(t, jan(5, 10, 0))
	masked := e.router(jan(5, 9, 0), true)
	key1 := e.nextKey()

	e.exec(t, `UPDATE reservations SET request_note = '連絡は09012345678かtaro@example.comへ' WHERE id = $1`, id)

	// the first time, and the same key and body again
	for range 2 {
		w := e.saveDraft(t, masked, id, 1, key1, nil)
		require.Equal(t, http.StatusOK, w.Code)
		body := w.Body.String()
		assert.Contains(t, body, "090******78")
		assert.Contains(t, body, "連絡は***か***")
		assert.NotContains(t, body, "09012345678")
		assert.NotContains(t, body, "taro@")
	}
}

// When saving a draft fails, counseling note and draft content are not logged.
func TestAdminReservations_DraftLog(t *testing.T) {
	e := newAdminResvEnv(t)
	id := e.book(t, jan(8, 10, 0))
	e.exec(t, `
		CREATE FUNCTION fail_draft_log() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'fail テスト タロウ 09012345678 秘密の問診 下書き内容'; END $$;
		CREATE TRIGGER fail_draft_log BEFORE INSERT ON treatment_record_drafts FOR EACH ROW EXECUTE FUNCTION fail_draft_log()`)

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	w := e.saveDraft(t, e.router(jan(8, 12, 0), false), id, 1, e.nextKey(), map[string]any{
		"counselingNote": "秘密の問診",
		"content":        "下書き内容",
	})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal error"}`, w.Body.String())
	assert.Contains(t, logged.String(), "SQLSTATE P0001")
	for _, private := range []string{"テスト タロウ", "09012345678", "秘密の問診", "下書き内容"} {
		assert.NotContains(t, logged.String(), private)
	}
	assert.Equal(t, "confirmed/1", e.state(t, id))
	assert.Equal(t, 0, e.count(t, `SELECT count(*) FROM treatment_record_drafts`))
}

// ---------- 問診 ----------

// counselingNote absent or null → 400 for all three write APIs; "" → 200 stored as null.
func TestCounselingNote_Validation(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	id := e.book(t, jan(8, 10, 0))
	validKey := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	validKey2 := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"

	base := func(key string) map[string]any {
		return map[string]any{
			"version": 1, "idempotencyKey": key,
			"staffId": e.staffID, "items": []any{},
		}
	}

	// complete: absent → 400
	b := base(validKey)
	delete(b, "counselingNote")
	assert.Equal(t, http.StatusBadRequest, doMenuRequest(t, r, http.MethodPost, e.basePath+"/"+id+"/complete", e.token, b).Code)

	// complete: null → 400
	b = base(validKey)
	b["counselingNote"] = nil
	assert.Equal(t, http.StatusBadRequest, doMenuRequest(t, r, http.MethodPost, e.basePath+"/"+id+"/complete", e.token, b).Code)

	// complete: "" → 200, returned as null
	b = base(validKey)
	b["counselingNote"] = ""
	res := decodeAdminResv(t, doMenuRequest(t, r, http.MethodPost, e.basePath+"/"+id+"/complete", e.token, b))
	assert.Equal(t, "completed", res.Status)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE counseling_note IS NULL`))

	// reopen to test draft and update (version becomes 3)
	decodeAdminResv(t, e.post(t, r, id, "reopen", 2))

	baseV := func(key string, ver int) map[string]any {
		return map[string]any{
			"version": ver, "idempotencyKey": key,
			"staffId": e.staffID, "items": []any{},
		}
	}

	// draft: absent → 400
	b = baseV(validKey2, 3)
	delete(b, "counselingNote")
	assert.Equal(t, http.StatusBadRequest, doMenuRequest(t, r, http.MethodPut, e.basePath+"/"+id+"/draft", e.token, b).Code)

	// draft: null → 400
	b = baseV(validKey2, 3)
	b["counselingNote"] = nil
	assert.Equal(t, http.StatusBadRequest, doMenuRequest(t, r, http.MethodPut, e.basePath+"/"+id+"/draft", e.token, b).Code)

	assert.Equal(t, "confirmed/3", e.state(t, id), "bad requests must not change state")

	// draft: "" → 200, stored and returned as null; version becomes 4
	b = baseV(validKey2, 3)
	b["counselingNote"] = ""
	draftRes := decodeAdminResv(t, doMenuRequest(t, r, http.MethodPut, e.basePath+"/"+id+"/draft", e.token, b))
	require.NotNil(t, draftRes.Draft)
	assert.Nil(t, draftRes.Draft.CounselingNote)

	// complete again to get a record for update test (version is 4)
	validKey3 := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	b = baseV(validKey3, 4)
	b["counselingNote"] = ""
	recRes := decodeAdminResv(t, doMenuRequest(t, r, http.MethodPost, e.basePath+"/"+id+"/complete", e.token, b))
	require.NotNil(t, recRes.TreatmentRecordID)
	recID := *recRes.TreatmentRecordID

	// update record: absent → 400
	e.exec(t, `UPDATE treatment_records SET counseling_note = '消えない問診' WHERE id = $1`, recID)
	at := e.recordUpdatedAt(t, recID)
	assert.Equal(t, http.StatusBadRequest, doMenuRequest(t, cr, http.MethodPut, "/api/admin/tenants/shop/treatment-records/"+recID, e.token,
		map[string]any{"staffId": e.staffID, "items": []any{}, "updatedAt": at}).Code)

	// update record: null → 400
	assert.Equal(t, http.StatusBadRequest, doMenuRequest(t, cr, http.MethodPut, "/api/admin/tenants/shop/treatment-records/"+recID, e.token,
		map[string]any{"staffId": e.staffID, "items": []any{}, "counselingNote": nil, "updatedAt": at}).Code)

	// update record absent/null → state unchanged (completed/5 from the final complete)
	assert.Equal(t, "completed/5", e.state(t, id), "bad update requests must not change state")
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE id = $1 AND counseling_note = '消えない問診'`, recID))

	// update record: "" → 200, returned as null
	w := doMenuRequest(t, cr, http.MethodPut, "/api/admin/tenants/shop/treatment-records/"+recID, e.token,
		map[string]any{"staffId": e.staffID, "items": []any{}, "counselingNote": "", "updatedAt": at})
	assert.Nil(t, decodeTreatmentRecord(t, w).CounselingNote)
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM treatment_records WHERE id = $1 AND counseling_note IS NULL`, recID))
}

// counselingNote is saved by complete and update record and appears in customer detail.
// The customer's counselingNote field is not changed.
func TestCounselingNote_Persistence(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(8, 12, 0), false)
	cr := newCustomerRouter(t, e, jan(8, 12, 0), false)
	e.exec(t, `UPDATE customers SET counseling_note = '元の問診' WHERE id = $1`, e.customerID)

	id := e.book(t, jan(8, 10, 0))

	// complete with counselingNote
	res := decodeAdminResv(t, e.completeWithKey(t, r, id, 1, e.nextKey(), map[string]any{"counselingNote": "初回の問診"}))
	require.NotNil(t, res.TreatmentRecordID)
	recID := *res.TreatmentRecordID

	// returned in customer records
	rec := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records[0]
	require.NotNil(t, rec.CounselingNote)
	assert.Equal(t, "初回の問診", *rec.CounselingNote)

	// update record with a different counselingNote
	rec2 := decodeTreatmentRecord(t, e.updateRecord(t, cr, recID, map[string]any{
		"staffId": e.staffID, "items": []any{}, "counselingNote": "更新後の問診",
	}))
	require.NotNil(t, rec2.CounselingNote)
	assert.Equal(t, "更新後の問診", *rec2.CounselingNote)

	// updated value appears in customer records
	rec3 := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Records[0]
	require.NotNil(t, rec3.CounselingNote)
	assert.Equal(t, "更新後の問診", *rec3.CounselingNote)

	// customer-level counselingNote unchanged
	customer := decodeCustomer(t, doGetCustomer(t, cr, "shop", e.token, e.customerID)).Customer
	require.NotNil(t, customer.CounselingNote)
	assert.Equal(t, "元の問診", *customer.CounselingNote)
}

// ---------- 予定表 ----------

func (e *adminResvEnv) getSchedule(t *testing.T, r *gin.Engine, query string) model.AdminSchedule {
	t.Helper()
	w := doMenuRequest(t, r, http.MethodGet, e.basePath+"/schedule"+query, e.token, nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var s model.AdminSchedule
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &s))
	return s
}

func schedResvIDs(s model.AdminSchedule) []string {
	ids := make([]string, len(s.Reservations))
	for i, r := range s.Reservations {
		ids[i] = r.ID
	}
	return ids
}

func schedStaffIDs(s model.AdminSchedule) []string {
	ids := make([]string, len(s.Staff))
	for i, st := range s.Staff {
		ids[i] = st.ID
	}
	return ids
}

func schedResvMap(s model.AdminSchedule) map[string]model.AdminReservation {
	m := make(map[string]model.AdminReservation)
	for _, r := range s.Reservations {
		m[r.ID] = r
	}
	return m
}

func TestSchedule_Boundaries(t *testing.T) {
	e := newAdminResvEnv(t)
	// second staff avoids overlap between bookings that straddle the boundary
	staff2 := insertActiveStaff(t, e.db, e.tenantID, "スタッフ2")
	r := e.router(jan(5, 9, 0), false)

	// days=3: 2027-01-05 00:00 to 2027-01-08 00:00 JST (exclusive)
	last := e.book(t, jan(7, 23, 30))
	outside := insertWebBooking(t, e.db, e.tenantID, staff2, e.customerID, jan(8, 0, 0), jan(8, 1, 0), "テスト タロウ", "09012345678", "taro@example.com", "boundary-out")

	sched := e.getSchedule(t, r, "?from=2027-01-05&days=3")
	assert.Contains(t, schedResvIDs(sched), last)
	assert.NotContains(t, schedResvIDs(sched), outside)
	assert.Equal(t, "2027-01-05", sched.From)
	assert.Equal(t, 3, sched.Days)
	assert.Equal(t, "10:00", sched.OpenTime)
	assert.Equal(t, "19:00", sched.CloseTime)
	assert.Equal(t, []int{0}, sched.ClosedWeekdays)
	assert.Contains(t, sched.Now, "+09:00")
}

func TestSchedule_DaysParam(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 9, 0), false)

	for _, days := range []string{"1", "3", "7", "14", "30"} {
		w := doMenuRequest(t, r, http.MethodGet, e.basePath+"/schedule?days="+days, e.token, nil)
		assert.Equal(t, http.StatusOK, w.Code, "days=%s", days)
	}
	for _, days := range []string{"0", "2", "31", "-1", "abc", ""} {
		w := doMenuRequest(t, r, http.MethodGet, e.basePath+"/schedule?days="+days, e.token, nil)
		assert.Equal(t, http.StatusBadRequest, w.Code, "days=%s", days)
		assert.JSONEq(t, `{"error":"invalid request","fields":["days"]}`, w.Body.String(), "days=%s", days)
	}
	for _, from := range []string{"2027-02-30", "2027-1-5", "abc", ""} {
		w := doMenuRequest(t, r, http.MethodGet, e.basePath+"/schedule?from="+from, e.token, nil)
		assert.Equal(t, http.StatusBadRequest, w.Code, "from=%s", from)
		assert.JSONEq(t, `{"error":"invalid request","fields":["from"]}`, w.Body.String(), "from=%s", from)
	}
}

func TestSchedule_Isolation(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 9, 0), false)

	confirmed := e.book(t, jan(5, 10, 0))
	cancelled := e.book(t, jan(5, 11, 0))
	e.cancel(t, cancelled)
	block := insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(5, 12, 0), jan(5, 13, 0))

	// inactive staff with no reservation in this period: not in staff list
	inactiveID := insertInactiveStaff(t, e.db, e.tenantID, "停止中")
	// inactive staff with a reservation: in staff list
	inactiveWithID := insertInactiveStaff(t, e.db, e.tenantID, "停止中あり")
	inactiveBook := insertBookingReservation(t, e.db, e.tenantID, inactiveWithID, e.customerID, jan(5, 14, 0), jan(5, 15, 0))

	// a staff member who was deleted later: the reservation must not disappear
	leftID := insertInactiveStaff(t, e.db, e.tenantID, "退職")
	leftBook := insertBookingReservation(t, e.db, e.tenantID, leftID, e.customerID, jan(5, 16, 0), jan(5, 17, 0))
	e.exec(t, `UPDATE staff SET deleted_at = now() WHERE id = $1`, leftID)

	// deleted reservation: not included
	deleted := e.book(t, jan(5, 15, 0))
	e.exec(t, `UPDATE reservations SET deleted_at = now() WHERE id = $1`, deleted)

	// other tenant's data must not appear
	other := newAdminResvShop(t, e.db, "sched-iso-other")
	otherBook := other.book(t, jan(5, 10, 0))
	e.exec(t, `UPDATE customers SET phone_number = '08099998888', email = 'other@example.com', note = '他店のメモ', counseling_note = '他店の問診' WHERE id = $1`, other.customerID)
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-10','他店の記録の問診')`, other.tenantID, other.customerID, other.staffID)
	for _, path := range []string{"", "/recent", "/schedule?from=2027-01-05"} {
		w := doMenuRequest(t, r, http.MethodGet, e.basePath+path, e.token, nil)
		require.Equal(t, http.StatusOK, w.Code, path)
		for _, secret := range []string{otherBook, other.customerID, other.staffID, "他店の", "08099998888", "other@example.com"} {
			assert.NotContains(t, w.Body.String(), secret, path)
		}
	}

	sched := e.getSchedule(t, r, "?from=2027-01-05&days=1")
	ids := schedResvIDs(sched)
	sids := schedStaffIDs(sched)

	assert.Contains(t, ids, confirmed)
	assert.NotContains(t, ids, cancelled, "cancelled must be excluded")
	assert.Contains(t, ids, block)
	assert.Contains(t, ids, inactiveBook)
	assert.Contains(t, ids, leftBook)
	assert.Contains(t, sids, leftID)
	assert.NotContains(t, ids, deleted)

	assert.Contains(t, sids, e.staffID)
	assert.NotContains(t, sids, inactiveID, "inactive without reservation must be excluded")
	assert.Contains(t, sids, inactiveWithID, "inactive with reservation must be included")
	assert.NotContains(t, sids, other.staffID)
}

func TestSchedule_CustomerFields(t *testing.T) {
	e := newAdminResvEnv(t)
	e.exec(t, `UPDATE customers SET note = 'テストメモ' WHERE id = $1`, e.customerID)

	// am (10:00) and pm (14:00) same day; block has no customer
	am := e.book(t, jan(5, 10, 0))
	pm := e.book(t, jan(5, 14, 0))
	nextDay := e.book(t, jan(6, 10, 0))
	block := insertBlockReservation(t, e.db, e.tenantID, e.staffID, jan(5, 15, 0), jan(5, 16, 0))

	// linked record for am: excluded for am (same start_at), counts for pm and nextDay
	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, &am, "2027-01-05", nil)
	// linked record for an evening visit: later than am and pm, so it is not their last visit
	evening := e.book(t, jan(5, 18, 0))
	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, &evening, "2027-01-05", nil)
	// unlinked record Jan 4: counts for all three (visited_on < reservation date)
	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-04", nil)
	// unlinked Jan 5: visited_on not strictly before Jan 5, doesn't count for am or pm
	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2027-01-05", nil)
	// deleted record Jan 3: not counted
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, deleted_at) VALUES ($1,$2,$3,'2027-01-03',now())`, e.tenantID, e.customerID, e.staffID)
	// other customer's record: not counted
	otherCust := insertFullCustomer(t, e.db, e.tenantID, "べつ の ひと", nil, nil, nil)
	otherBook := e.book(t, jan(5, 9, 0))
	e.exec(t, `UPDATE reservations SET customer_id = $1 WHERE id = $2`, otherCust, otherBook)
	insertTreatmentRecord(t, e.db, e.tenantID, otherCust, e.staffID, &otherBook, "2027-01-05", nil)

	r := e.router(jan(5, 9, 0), false)
	sched := e.getSchedule(t, r, "?from=2027-01-05&days=3")
	m := schedResvMap(sched)

	// am: own linked record excluded; unlinked Jan 4 is latest before Jan 5
	require.NotNil(t, m[am].LastVisitedOn)
	assert.Equal(t, "2027-01-04", *m[am].LastVisitedOn)
	require.NotNil(t, m[am].CustomerNote)
	assert.Equal(t, "テストメモ", *m[am].CustomerNote)

	// pm: linked am record (start Jan5 10:00 < Jan5 14:00) with visited_on Jan 5; latest = Jan 5
	require.NotNil(t, m[pm].LastVisitedOn)
	assert.Equal(t, "2027-01-05", *m[pm].LastVisitedOn)

	// nextDay: linked am record counts (start Jan5 10:00 < Jan6 10:00); latest = Jan 5
	require.NotNil(t, m[nextDay].LastVisitedOn)
	assert.Equal(t, "2027-01-05", *m[nextDay].LastVisitedOn)

	// block: no customer
	assert.Nil(t, m[block].CustomerNote)
	assert.Nil(t, m[block].LastVisitedOn)
	assert.Equal(t, []model.CounselingNoteEntry{}, m[block].CounselingNotes)
}

func TestSchedule_CounselingNotes(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 9, 0), false)
	id := e.book(t, jan(5, 10, 0))

	vs := func(s string) *string { return &s }
	get := func() []model.CounselingNoteEntry {
		return schedResvMap(e.getSchedule(t, r, "?from=2027-01-05"))[id].CounselingNotes
	}

	// no records → []
	assert.Equal(t, []model.CounselingNoteEntry{}, get())

	// record without counseling_note → not included
	insertTreatmentRecord(t, e.db, e.tenantID, e.customerID, e.staffID, nil, "2026-12-01", nil)
	assert.Equal(t, []model.CounselingNoteEntry{}, get())

	// deleted record with note → not included
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note, deleted_at) VALUES ($1,$2,$3,'2026-12-10','削除問診',now())`, e.tenantID, e.customerID, e.staffID)
	assert.Equal(t, []model.CounselingNoteEntry{}, get())

	// other customer's note → not included
	otherCust := insertFullCustomer(t, e.db, e.tenantID, "べつ の ひと", nil, nil, nil)
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-10','他人の問診')`, e.tenantID, otherCust, e.staffID)
	assert.Equal(t, []model.CounselingNoteEntry{}, get())

	// draft counseling_note → not included
	e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"counselingNote": "下書き問診"})
	assert.Equal(t, []model.CounselingNoteEntry{}, get())

	// 1 dated record note
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-15','問診A')`, e.tenantID, e.customerID, e.staffID)
	assert.Equal(t, []model.CounselingNoteEntry{{Note: "問診A", VisitedOn: vs("2026-12-15")}}, get())

	// customer-level counseling_note + 1 dated record → dateless first, then dated
	e.exec(t, `UPDATE customers SET counseling_note = '日付なし問診' WHERE id = $1`, e.customerID)
	assert.Equal(t, []model.CounselingNoteEntry{
		{Note: "日付なし問診", VisitedOn: nil},
		{Note: "問診A", VisitedOn: vs("2026-12-15")},
	}, get())

	// 3 dated records: only newest 2, oldest first; customer-level not included
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-20','問診B'),($1,$2,$3,'2026-12-25','問診C')`, e.tenantID, e.customerID, e.staffID)
	assert.Equal(t, []model.CounselingNoteEntry{
		{Note: "問診B", VisitedOn: vs("2026-12-20")},
		{Note: "問診C", VisitedOn: vs("2026-12-25")},
	}, get())

	// same-day ordering: newer created_at wins for "newest" selection, oldest first in return
	// With D inserted later than C (both Dec 25): newest 2 = D, C → return C then D
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-25','問診D')`, e.tenantID, e.customerID, e.staffID)
	got := get()
	require.Len(t, got, 2)
	assert.Equal(t, "2026-12-25", *got[0].VisitedOn)
	assert.Equal(t, "2026-12-25", *got[1].VisitedOn)
	assert.Equal(t, "問診C", got[0].Note)
	assert.Equal(t, "問診D", got[1].Note)
}

func TestSchedule_Draft(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 9, 0), false)
	id := e.book(t, jan(5, 10, 0))

	// no draft before saving
	assert.Nil(t, schedResvMap(e.getSchedule(t, r, "?from=2027-01-05"))[id].Draft)

	// save draft: response also carries the 3 new fields
	draftRes := decodeAdminResv(t, e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"note": "メモ"}))
	assert.Equal(t, []model.CounselingNoteEntry{}, draftRes.CounselingNotes)

	// schedule shows the draft
	m := schedResvMap(e.getSchedule(t, r, "?from=2027-01-05"))
	require.NotNil(t, m[id].Draft)
	require.NotNil(t, m[id].Draft.Note)
	assert.Equal(t, "メモ", *m[id].Draft.Note)
}

// The answers of the saves have the same three fields, with their values.
func TestSchedule_FieldsInSaves(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 12, 0), false)
	id := e.book(t, jan(5, 10, 0))
	e.exec(t, `UPDATE customers SET note = 'お客様のメモ', counseling_note = '日付なしの問診' WHERE id = $1`, e.customerID)
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-09','前の問診')`, e.tenantID, e.customerID, e.staffID)

	check := func(name string, w *httptest.ResponseRecorder, notes ...string) {
		t.Helper()
		res := decodeAdminResv(t, w)
		got := []string{}
		for _, entry := range res.CounselingNotes {
			got = append(got, entry.Note)
		}
		assert.Equal(t, notes, got, name)
		require.NotNil(t, res.CustomerNote, name)
		assert.Equal(t, "お客様のメモ", *res.CustomerNote, name)
		require.NotNil(t, res.LastVisitedOn, name)
		assert.Equal(t, "2026-12-09", *res.LastVisitedOn, name)
	}
	check("draft", e.saveDraft(t, r, id, 1, e.nextKey(), map[string]any{"counselingNote": "途中の問診"}), "日付なしの問診", "前の問診")
	check("complete", e.completeWithKey(t, r, id, 2, e.nextKey(), map[string]any{"counselingNote": "今回の問診"}), "前の問診", "今回の問診")
	check("reopen", e.post(t, r, id, "reopen", 3), "日付なしの問診", "前の問診")
}

func TestSchedule_ChangesReflect(t *testing.T) {
	e := newAdminResvEnv(t)
	r := e.router(jan(5, 9, 0), false)
	r12 := e.router(jan(5, 12, 0), false)

	am := e.book(t, jan(5, 10, 0))
	pm := e.book(t, jan(5, 14, 0))

	// before completion: pm has no lastVisitedOn
	assert.Nil(t, schedResvMap(e.getSchedule(t, r, "?from=2027-01-05"))[pm].LastVisitedOn)

	// complete am: response carries the 3 new fields
	completeRes := decodeAdminResv(t, e.complete(t, r12, am, 1))
	assert.Equal(t, []model.CounselingNoteEntry{}, completeRes.CounselingNotes)
	assert.Nil(t, completeRes.LastVisitedOn)

	// pm now sees am's visit
	require.NotNil(t, schedResvMap(e.getSchedule(t, r, "?from=2027-01-05"))[pm].LastVisitedOn)
	assert.Equal(t, "2027-01-05", *schedResvMap(e.getSchedule(t, r, "?from=2027-01-05"))[pm].LastVisitedOn)

	// reopen am: response also carries the 3 new fields
	reopenRes := decodeAdminResv(t, e.post(t, r12, am, "reopen", 2))
	assert.Equal(t, []model.CounselingNoteEntry{}, reopenRes.CounselingNotes)

	// pm's lastVisitedOn gone after reopen
	assert.Nil(t, schedResvMap(e.getSchedule(t, r, "?from=2027-01-05"))[pm].LastVisitedOn)
}

func TestSchedule_JSTBoundary(t *testing.T) {
	e := newAdminResvEnv(t)
	e.book(t, jan(5, 0, 0)) // midnight JST Jan 5

	// 2027-01-04 14:59:59 UTC = 2027-01-04 23:59:59 JST
	beforeMidnight := time.Date(2027, 1, 4, 14, 59, 59, 0, time.UTC)
	// 2027-01-04 15:00:00 UTC = 2027-01-05 00:00:00 JST
	atMidnight := time.Date(2027, 1, 4, 15, 0, 0, 0, time.UTC)

	sched := e.getSchedule(t, e.router(beforeMidnight, false), "")
	assert.Equal(t, "2027-01-04", sched.Today)
	assert.Equal(t, "2027-01-04", sched.From)
	assert.Empty(t, sched.Reservations)

	sched = e.getSchedule(t, e.router(atMidnight, false), "")
	assert.Equal(t, "2027-01-05", sched.Today)
	assert.Equal(t, "2027-01-05", sched.From)
	assert.Len(t, sched.Reservations, 1)
}

func TestSchedule_Public(t *testing.T) {
	e := newAdminResvEnv(t)
	e.exec(t, `UPDATE customers SET note = 'ひみつメモ', counseling_note = '問診ひみつ' WHERE id = $1`, e.customerID)

	pub := newResvRouterDB(t, e.db, fixedResvNow)
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-09','記録のひみつ')`, e.tenantID, e.customerID, e.staffID)
	key := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	req := resvBody(e.menuID, "10:00", key)
	req["phone"] = "09012345678" // the customer who has the notes
	// the first time, and the same request again
	for range 2 {
		w := doPostReserve(t, pub, "shop", req)
		require.Less(t, w.Code, 300, w.Body.String())
		for _, secret := range []string{"counselingNotes", "customerNote", "lastVisitedOn", "ひみつ", "2026-12-09"} {
			assert.NotContains(t, w.Body.String(), secret, "public API must not expose %s", secret)
		}
	}
	assert.Equal(t, 1, e.count(t, `SELECT count(*) FROM reservations WHERE idempotency_key = $1 AND customer_id = $2`, key, e.customerID))
}

func TestSchedule_Mask(t *testing.T) {
	e := newAdminResvEnv(t)
	e.exec(t, `UPDATE customers SET note = '連絡先09012345678' WHERE id = $1`, e.customerID)
	e.exec(t, `INSERT INTO treatment_records (tenant_id, customer_id, staff_id, visited_on, counseling_note) VALUES ($1,$2,$3,'2026-12-01','問診taro@example.com')`, e.tenantID, e.customerID, e.staffID)
	e.book(t, jan(5, 10, 0))

	masked := e.router(jan(5, 9, 0), true)
	plain := e.router(jan(5, 9, 0), false)

	for _, path := range []string{"", "/recent", "/schedule?from=2027-01-05"} {
		maskedBody := doMenuRequest(t, masked, http.MethodGet, e.basePath+path, e.token, nil).Body.String()
		assert.NotContains(t, maskedBody, "09012345678", path)
		assert.NotContains(t, maskedBody, "taro@", path)

		plainBody := doMenuRequest(t, plain, http.MethodGet, e.basePath+path, e.token, nil).Body.String()
		assert.Contains(t, plainBody, "09012345678", path)
		assert.Contains(t, plainBody, "taro@example.com", path)
	}
}
