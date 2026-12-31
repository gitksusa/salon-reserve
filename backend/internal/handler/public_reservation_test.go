package handler_test

import (
	"bytes"
	"context"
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
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

var fixedResvNow = func() time.Time {
	// 2027-01-07 00:30 JST = 2027-01-06 15:30 UTC
	return time.Date(2027, 1, 6, 15, 30, 0, 0, time.UTC)
}

var resvJST = time.FixedZone("Asia/Tokyo", 9*60*60)

func newResvDB(t *testing.T) *sql.DB {
	t.Helper()
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)
	return db
}

func setupResvTenantDB(t *testing.T, db *sql.DB, slug, name string) string {
	t.Helper()
	tenantID := insertTenant(t, db, slug, name)
	_, err := db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO tenant_site_settings (tenant_id, template_type) VALUES ($1, 'trust')`, tenantID)
	require.NoError(t, err)
	return tenantID
}

func newResvRouterDB(t *testing.T, db *sql.DB, nowFn func() time.Time) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	publicRepo := repository.NewPublicRepository(db)
	publicH := handler.NewPublicHandler(publicRepo, nowFn)
	r.POST("/api/public/tenants/:slug/reservations", publicH.CreateReservation)
	r.GET("/api/public/tenants/:slug/availability", publicH.GetAvailability)
	return r
}

func doPostReserve(t *testing.T, r *gin.Engine, slug string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/public/tenants/"+slug+"/reservations", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func doPostRaw(r *gin.Engine, slug, contentType, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/public/tenants/"+slug+"/reservations", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	r.ServeHTTP(w, req)
	return w
}

// resvBody is a valid request for a 60 minute, 5500 yen menu on 2027-01-08.
func resvBody(menuID, start, idemKey string) map[string]interface{} {
	return map[string]interface{}{
		"menuIds": []string{menuID}, "date": "2027-01-08", "time": start,
		"totalMinutes": 60, "totalPrice": 5500,
		"lastNameKana": "テスト", "firstNameKana": "タロウ",
		"phone": "09000000000", "email": "test@example.com",
		"contactMethod": "email", "visitType": "first", "requestNote": "",
		"idempotencyKey": idemKey,
	}
}

// countResults counts responses by "status error", for example "409 slot unavailable".
func countResults(ws []*httptest.ResponseRecorder) map[string]int {
	got := map[string]int{}
	for _, w := range ws {
		var resp struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		got[strings.TrimSpace(fmt.Sprintf("%d %s", w.Code, resp.Error))]++
	}
	return got
}

// waitForLock returns once a query containing the text is waiting for a lock.
func waitForLock(t *testing.T, db *sql.DB, text string) {
	t.Helper()
	require.Eventually(t, func() bool {
		var waiting bool
		err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid()
			AND wait_event_type = 'Lock' AND strpos(query, $1) > 0)`, text).Scan(&waiting)
		return err == nil && waiting
	}, 4*time.Second, 10*time.Millisecond)
}

// insertWebBooking inserts a confirmed web booking with all required fields.
func insertWebBooking(t *testing.T, db *sql.DB, tenantID, staffID, customerID string, startAt, endAt time.Time, nameKana, phone, email, idemKey string) string {
	t.Helper()
	var id string
	err := db.QueryRow(`
		INSERT INTO reservations (
			tenant_id, customer_id, staff_id, kind, source, status,
			is_nominated, start_at, end_at, total_price,
			guest_name_kana, guest_phone, guest_email, contact_method, visit_type, idempotency_key
		) VALUES ($1,$2,$3,'booking','web','confirmed',false,$4,$5,0,$6,$7,$8,'email','first',$9)
		RETURNING id`,
		tenantID, customerID, staffID, startAt, endAt, nameKana, phone, email, idemKey,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

// ============================================================
// 入力の検査テスト（表の形）
// ============================================================

func TestCreateReservation_InputValidation(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "valid-salon", "検証テスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分コース", 5500, 60)

	r := newResvRouterDB(t, db, fixedResvNow)

	idemCounter := 0
	post := func(overrides map[string]interface{}) *httptest.ResponseRecorder {
		idemCounter++
		body := map[string]interface{}{
			"menuIds":        []string{menuID},
			"date":           "2027-01-08",
			"time":           "15:00",
			"totalMinutes":   60,
			"totalPrice":     5500,
			"lastNameKana":   "ヤマダ",
			"firstNameKana":  "ハナコ",
			"phone":          "09012345678",
			"email":          "hanako@example.com",
			"contactMethod":  "email",
			"visitType":      "first",
			"requestNote":    "",
			"idempotencyKey": fmt.Sprintf("ffffffff-ffff-ffff-ffff-%012d", idemCounter),
		}
		for k, v := range overrides {
			if v == nil {
				delete(body, k)
			} else {
				body[k] = v
			}
		}
		return doPostReserve(t, r, "valid-salon", body)
	}

	fieldsOf := func(w *httptest.ResponseRecorder) []string {
		t.Helper()
		require.Equal(t, http.StatusBadRequest, w.Code, "body: %s", w.Body.String())
		var resp struct {
			Fields []string `json:"fields"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Fields
	}

	responseHasNoInput := func(w *httptest.ResponseRecorder) {
		t.Helper()
		body := w.Body.String()
		assert.NotContains(t, body, "09012345678", "phone must not appear in response")
		assert.NotContains(t, body, "hanako@example.com", "email must not appear in response")
	}

	cases := []struct {
		name       string
		body       map[string]interface{}
		wantFields []string // nil = expect 201
	}{
		// ---- lastNameKana ----
		{"半角カナは正規化される", map[string]interface{}{"lastNameKana": "ﾔﾏﾀﾞ"}, nil},
		{"ひらがなはカタカナに変換", map[string]interface{}{"lastNameKana": "やまだ"}, nil},
		{"前後空白は除去", map[string]interface{}{"lastNameKana": "　ヤマダ　"}, nil},
		{"menuIdsが空", map[string]interface{}{"menuIds": []string{}}, []string{"menuIds"}},
		{"menuIdsが重複", map[string]interface{}{"menuIds": []string{menuID, strings.ToUpper(menuID)}}, []string{"menuIds"}},
		{"存在しない日付", map[string]interface{}{"date": "2027-02-30"}, []string{"date"}},
		{"1桁の時刻", map[string]interface{}{"time": "9:00"}, []string{"time"}},
		{"dateがなくtimeも誤り", map[string]interface{}{"date": nil, "time": "99:99"}, []string{"date", "time"}},
		{"合計がない", map[string]interface{}{"totalMinutes": nil, "totalPrice": nil}, []string{"totalMinutes", "totalPrice"}},
		{"合計がマイナス", map[string]interface{}{"totalPrice": -1}, []string{"totalPrice"}},
		{"決まった値以外", map[string]interface{}{"contactMethod": "line", "visitType": "x"}, []string{"contactMethod", "visitType"}},
		{"キーがUUIDでない", map[string]interface{}{"idempotencyKey": "abc"}, []string{"idempotencyKey"}},
		{"漢字は誤り", map[string]interface{}{"lastNameKana": "山田"}, []string{"lastNameKana"}},
		{"ローマ字は誤り", map[string]interface{}{"lastNameKana": "Yamada"}, []string{"lastNameKana"}},
		{"空文字は誤り", map[string]interface{}{"lastNameKana": ""}, []string{"lastNameKana"}},
		{"31文字は誤り", map[string]interface{}{"lastNameKana": strings.Repeat("ア", 31)}, []string{"lastNameKana"}},
		{"30文字は正常", map[string]interface{}{"lastNameKana": strings.Repeat("ア", 30)}, nil},
		// ---- phone ----
		{"全角数字とハイフン", map[string]interface{}{"phone": "０９０−１２３４−５６７８"}, nil},
		{"カッコと空白あり", map[string]interface{}{"phone": "(03) 1234-5678"}, nil},
		{"短すぎる電話番号", map[string]interface{}{"phone": "12345"}, []string{"phone"}},
		{"国際形式は誤り", map[string]interface{}{"phone": "+81 90 1234 5678"}, []string{"phone"}},
		// ---- email ----
		{"ドットなしドメイン", map[string]interface{}{"email": "a@b"}, []string{"email"}},
		{"ドメインがIPアドレス", map[string]interface{}{"email": "a@[192.0.2.1]"}, []string{"email"}},
		{"表示名ありは誤り", map[string]interface{}{"email": "名前 <a@b.jp>"}, []string{"email"}},
		{"改行入りは誤り", map[string]interface{}{"email": "a\nb@example.com"}, []string{"email"}},
		// ---- requestNote ----
		{"500文字は正常", map[string]interface{}{"requestNote": strings.Repeat("あ", 500)}, nil},
		{"501文字は誤り", map[string]interface{}{"requestNote": strings.Repeat("あ", 501)}, []string{"requestNote"}},
		// ---- 複数エラー ----
		{"phone+email両方誤り", map[string]interface{}{"phone": "12345", "email": "a@b"}, []string{"phone", "email"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// every case uses the same slot, so start from an empty table
			_, err := db.Exec(`TRUNCATE reservations CASCADE`)
			require.NoError(t, err)
			w := post(tc.body)
			if tc.wantFields == nil {
				assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
			} else {
				fields := fieldsOf(w)
				assert.ElementsMatch(t, tc.wantFields, fields)
				responseHasNoInput(w)
			}
		})
	}
}

// Names and phone numbers are stored in one form, whatever the customer typed.
func TestCreateReservation_StoresNormalizedValues(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "norm", "そろえるテスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	r := newResvRouterDB(t, db, fixedResvNow)

	body := resvBody(menuID, "10:00", "00000000-0000-0000-0000-0000000000c1")
	body["lastNameKana"] = "　ﾔﾏﾀﾞ "
	body["firstNameKana"] = "はなこ"
	body["phone"] = "０９０−１２３４−５６７８"
	body["email"] = " a@example.com "
	body["requestNote"] = "  1行目\n2行目  "
	body["contactMethod"] = "phone"
	body["visitType"] = "repeat"
	w := doPostReserve(t, r, "norm", body)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var got [11]string
	var startAt, endAt time.Time
	require.NoError(t, db.QueryRow(`
		SELECT r.guest_name_kana, r.guest_phone, r.guest_email, r.request_note, r.contact_method,
			r.visit_type, r.kind, r.source, r.status, c.name_kana, c.phone_number, r.start_at, r.end_at
		FROM reservations r JOIN customers c ON c.id = r.customer_id WHERE r.tenant_id = $1`, tenantID,
	).Scan(&got[0], &got[1], &got[2], &got[3], &got[4], &got[5], &got[6], &got[7], &got[8], &got[9], &got[10], &startAt, &endAt))
	assert.Equal(t, [11]string{
		"ヤマダ ハナコ", "09012345678", "a@example.com", "1行目\n2行目", "phone",
		"repeat", "booking", "web", "confirmed", "ヤマダ ハナコ", "09012345678",
	}, got)
	assert.True(t, startAt.Equal(time.Date(2027, 1, 8, 10, 0, 0, 0, resvJST)), startAt)
	assert.True(t, endAt.Equal(time.Date(2027, 1, 8, 11, 0, 0, 0, resvJST)), endAt)
}

// Requests that are broken as a whole get 400 with an empty list of fields.
func TestCreateReservation_BrokenRequest(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "broken", "形の誤り")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	r := newResvRouterDB(t, db, fixedResvNow)

	b, err := json.Marshal(resvBody(menuID, "10:00", "00000000-0000-0000-0000-0000000000d1"))
	require.NoError(t, err)
	good := string(b)
	const jsonType = "application/json"

	cases := []struct{ name, contentType, body string }{
		{"Content-Typeなし", "", good},
		{"似た名前のContent-Type", "application/jsonp", good},
		{"フォームの形", "application/x-www-form-urlencoded", good},
		{"空", jsonType, ""},
		{"途中で切れている", jsonType, good[:len(good)-1]},
		{"配列", jsonType, "[" + good + "]"},
		{"後ろに余分なJSON", jsonType, good + "{}"},
		{"後ろに余分な閉じかっこ", jsonType, good + "}"},
		{"知らない項目", jsonType, `{"tenantId":"x",` + good[1:]},
		{"文字コードの誤り", jsonType, strings.Replace(good, "test@", "te\xffst@", 1)},
		{"16KBを超える", jsonType, good + strings.Repeat(" ", 16*1024)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doPostRaw(r, "broken", tc.contentType, tc.body)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.JSONEq(t, `{"error":"invalid request","fields":[]}`, w.Body.String())
		})
	}
	var cnt int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM reservations`).Scan(&cnt))
	assert.Equal(t, 0, cnt)

	w := doPostRaw(r, "no-such-salon", jsonType, "")
	assert.Equal(t, http.StatusNotFound, w.Code)
	w = doPostRaw(r, "broken", jsonType+"; charset=utf-8", good)
	assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
}

// ============================================================
// 確定テスト
// ============================================================

// test 1: response shape and DB state
func TestCreateReservation_Shape(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "shape-resv", "形テスト")
	insertActiveStaff(t, db, tenantID, "サンプル 花子")
	menuID := insertMenuRow(t, db, tenantID, "ワンカラー", 5500, 60)

	r := newResvRouterDB(t, db, fixedResvNow)
	body := map[string]interface{}{
		"menuIds":        []string{menuID},
		"date":           "2027-01-08",
		"time":           "15:00",
		"totalMinutes":   60,
		"totalPrice":     5500,
		"lastNameKana":   "テスト",
		"firstNameKana":  "タロウ",
		"phone":          "09000000000",
		"email":          "test@example.com",
		"contactMethod":  "email",
		"visitType":      "first",
		"requestNote":    "よろしくお願いします",
		"idempotencyKey": "00000000-0000-0000-0000-000000000001",
	}

	w := doPostReserve(t, r, "shape-resv", body)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	dec := json.NewDecoder(strings.NewReader(w.Body.String()))
	dec.DisallowUnknownFields()
	var resp struct {
		Reservation struct {
			Date        string `json:"date"`
			StartTime   string `json:"startTime"`
			EndTime     string `json:"endTime"`
			StaffName   string `json:"staffName"`
			IsNominated bool   `json:"isNominated"`
			Menus       []struct {
				Name            string `json:"name"`
				Price           int    `json:"price"`
				DurationMinutes int    `json:"durationMinutes"`
			} `json:"menus"`
			TotalMinutes int `json:"totalMinutes"`
			TotalPrice   int `json:"totalPrice"`
		} `json:"reservation"`
	}
	require.NoError(t, dec.Decode(&resp))

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	assert.Equal(t, []string{"reservation"}, keys(raw))

	r2 := resp.Reservation
	assert.Equal(t, "2027-01-08", r2.Date)
	assert.Equal(t, "15:00", r2.StartTime)
	assert.Equal(t, "16:00", r2.EndTime)
	assert.Equal(t, "サンプル 花子", r2.StaffName)
	assert.Contains(t, w.Body.String(), `"isNominated":false`)
	assert.Equal(t, 60, r2.TotalMinutes)
	assert.Equal(t, 5500, r2.TotalPrice)
	require.Len(t, r2.Menus, 1)
	assert.Equal(t, "ワンカラー", r2.Menus[0].Name)
	assert.Equal(t, 5500, r2.Menus[0].Price)
	assert.Equal(t, 60, r2.Menus[0].DurationMinutes)

	var cnt int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM reservations WHERE tenant_id = $1 AND kind='booking' AND status='confirmed'`, tenantID).Scan(&cnt))
	assert.Equal(t, 1, cnt)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM reservation_items WHERE tenant_id = $1`, tenantID).Scan(&cnt))
	assert.Equal(t, 1, cnt)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM customers WHERE tenant_id = $1`, tenantID).Scan(&cnt))
	assert.Equal(t, 1, cnt)

	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))

	bodyStr := w.Body.String()
	assert.NotContains(t, bodyStr, "09000000000")
	assert.NotContains(t, bodyStr, "test@example.com")
	assert.NotContains(t, bodyStr, "テスト タロウ")
	assert.NotContains(t, bodyStr, "よろしくお願いします")
}

// test 2: two menus, items in selection order, correct totals
func TestCreateReservation_TwoMenus(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "two-menu", "2メニューテスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuA := insertMenuRow(t, db, tenantID, "ワンカラー", 5500, 60)
	menuB := insertMenuRow(t, db, tenantID, "アート追加", 2200, 30)

	r := newResvRouterDB(t, db, fixedResvNow)
	body := map[string]interface{}{
		"menuIds":        []string{menuB, menuA}, // B first, then A
		"date":           "2027-01-08",
		"time":           "10:00",
		"totalMinutes":   90,
		"totalPrice":     7700,
		"lastNameKana":   "テスト",
		"firstNameKana":  "タロウ",
		"phone":          "09000000000",
		"email":          "test@example.com",
		"contactMethod":  "email",
		"visitType":      "first",
		"requestNote":    "",
		"idempotencyKey": "00000000-0000-0000-0000-000000000002",
	}
	w := doPostReserve(t, r, "two-menu", body)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var resp struct {
		Reservation struct {
			EndTime string `json:"endTime"`
			Menus   []struct {
				Name string `json:"name"`
			} `json:"menus"`
			TotalMinutes int `json:"totalMinutes"`
			TotalPrice   int `json:"totalPrice"`
		} `json:"reservation"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "11:30", resp.Reservation.EndTime)
	assert.Equal(t, 90, resp.Reservation.TotalMinutes)
	assert.Equal(t, 7700, resp.Reservation.TotalPrice)
	require.Len(t, resp.Reservation.Menus, 2)
	assert.Equal(t, "アート追加", resp.Reservation.Menus[0].Name)
	assert.Equal(t, "ワンカラー", resp.Reservation.Menus[1].Name)

	// The second response is read back from the database: same order
	w2 := doPostReserve(t, r, "two-menu", body)
	require.Equal(t, http.StatusOK, w2.Code, w2.Body.String())
	assert.JSONEq(t, w.Body.String(), w2.Body.String())

	// The order relies on every item having its own created_at
	var times int
	require.NoError(t, db.QueryRow(`SELECT COUNT(DISTINCT created_at) FROM reservation_items`).Scan(&times))
	assert.Equal(t, 2, times)
}

// test 3: first staff is busy → second staff used; both busy → slot unavailable
func TestCreateReservation_StaffFallback(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "staff-fb", "担当者フォールバック")
	staffA := insertActiveStaff(t, db, tenantID, "スタッフA")
	staffB := insertActiveStaff(t, db, tenantID, "スタッフB")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	slot := time.Date(2027, 1, 8, 10, 0, 0, 0, resvJST)
	slotEnd := time.Date(2027, 1, 8, 11, 0, 0, 0, resvJST)
	insertBlockReservation(t, db, tenantID, staffA, slot, slotEnd)

	r := newResvRouterDB(t, db, fixedResvNow)
	mkBody := func(key string) map[string]interface{} {
		return map[string]interface{}{
			"menuIds": []string{menuID}, "date": "2027-01-08", "time": "10:00",
			"totalMinutes": 60, "totalPrice": 5500,
			"lastNameKana": "テスト", "firstNameKana": "タロウ",
			"phone": "09000000000", "email": "test@example.com",
			"contactMethod": "email", "visitType": "first", "requestNote": "",
			"idempotencyKey": key,
		}
	}

	w := doPostReserve(t, r, "staff-fb", mkBody("00000000-0000-0000-0000-000000000031"))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var resp struct {
		Reservation struct {
			StaffName string `json:"staffName"`
		} `json:"reservation"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "スタッフB", resp.Reservation.StaffName)

	// staffA blocked + staffB occupied by first booking → both unavailable
	_ = staffB
	w2 := doPostReserve(t, r, "staff-fb", mkBody("00000000-0000-0000-0000-000000000032"))
	require.Equal(t, http.StatusConflict, w2.Code)
	assert.Contains(t, w2.Body.String(), "slot unavailable")
}

// test 4: closed/past/future slots → slot unavailable; phone cutoff → phone only
func TestCreateReservation_SlotRules(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "slot-rules", "枠ルール")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	_ = tenantID

	r := newResvRouterDB(t, db, fixedResvNow)

	trySlot := func(date, timeStr, idemKey string) *httptest.ResponseRecorder {
		body := map[string]interface{}{
			"menuIds": []string{menuID}, "date": date, "time": timeStr,
			"totalMinutes": 60, "totalPrice": 5500,
			"lastNameKana": "テスト", "firstNameKana": "タロウ",
			"phone": "09000000000", "email": "test@example.com",
			"contactMethod": "email", "visitType": "first", "requestNote": "",
			"idempotencyKey": idemKey,
		}
		return doPostReserve(t, r, "slot-rules", body)
	}

	t.Run("開店前は閉じている", func(t *testing.T) {
		w := trySlot("2027-01-08", "08:00", "00000000-0000-0000-0000-000000000041")
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "slot unavailable")
	})
	t.Run("30分刻みでない時刻は閉じている", func(t *testing.T) {
		w := trySlot("2027-01-08", "10:17", "00000000-0000-0000-0000-000000000042")
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "slot unavailable")
	})
	t.Run("定休日は閉じている", func(t *testing.T) {
		// 2027-01-10 is Sunday (default closed_weekdays={0})
		w := trySlot("2027-01-10", "10:00", "00000000-0000-0000-0000-000000000043")
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "slot unavailable")
	})
	t.Run("過去の枠は閉じている", func(t *testing.T) {
		// now JST = 2027-01-07 00:30; this slot is in the past
		w := trySlot("2027-01-06", "10:00", "00000000-0000-0000-0000-000000000044")
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "slot unavailable")
	})
	t.Run("61日先は閉じている", func(t *testing.T) {
		// now JST = 2027-01-07; maxDaysAhead=60; day 61 = 2027-03-09
		w := trySlot("2027-03-09", "10:00", "00000000-0000-0000-0000-000000000045")
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "slot unavailable")
	})
	t.Run("WEB締切を過ぎた枠はphone only", func(t *testing.T) {
		// default cutoff=24h; now=2027-01-07 00:30 JST; 2027-01-07 10:00 is 9.5h away
		w := trySlot("2027-01-07", "10:00", "00000000-0000-0000-0000-000000000046")
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "phone only")
	})
}

// test 5: other-tenant menu, inactive menu, price mismatch → menu changed
func TestCreateReservation_MenuChanged(t *testing.T) {
	db := newResvDB(t)
	tenantAID := setupResvTenantDB(t, db, "menu-chg-a", "店舗A")
	tenantBID := setupResvTenantDB(t, db, "menu-chg-b", "店舗B")
	insertActiveStaff(t, db, tenantAID, "スタッフA")
	menuA := insertMenuRow(t, db, tenantAID, "60分", 5500, 60)
	menuB := insertMenuRow(t, db, tenantBID, "60分B", 5500, 60)
	inactiveMenu := insertMenuRow(t, db, tenantAID, "停止メニュー", 3300, 30)
	_, err := db.Exec(`UPDATE menus SET is_active = false WHERE id = $1`, inactiveMenu)
	require.NoError(t, err)
	_ = tenantBID

	r := newResvRouterDB(t, db, fixedResvNow)
	mkBody := func(menuIDs []string, totalMinutes, totalPrice int, idemKey string) map[string]interface{} {
		return map[string]interface{}{
			"menuIds": menuIDs, "date": "2027-01-08", "time": "10:00",
			"totalMinutes": totalMinutes, "totalPrice": totalPrice,
			"lastNameKana": "テスト", "firstNameKana": "タロウ",
			"phone": "09000000000", "email": "test@example.com",
			"contactMethod": "email", "visitType": "first", "requestNote": "",
			"idempotencyKey": idemKey,
		}
	}
	chk := func(body map[string]interface{}) {
		t.Helper()
		w := doPostReserve(t, r, "menu-chg-a", body)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "menu changed")
	}

	t.Run("他店のメニュー", func(t *testing.T) {
		chk(mkBody([]string{menuB}, 60, 5500, "00000000-0000-0000-0000-000000000051"))
	})
	t.Run("停止中のメニュー", func(t *testing.T) {
		chk(mkBody([]string{inactiveMenu}, 30, 3300, "00000000-0000-0000-0000-000000000052"))
	})
	t.Run("料金の不一致", func(t *testing.T) {
		chk(mkBody([]string{menuA}, 60, 9999, "00000000-0000-0000-0000-000000000053"))
	})
	t.Run("時間の不一致", func(t *testing.T) {
		chk(mkBody([]string{menuA}, 999, 5500, "00000000-0000-0000-0000-000000000054"))
	})
}

// test 6: same phone+kana → same customer; customer email not updated; reservation stores new email
func TestCreateReservation_CustomerDedup(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "cust-dup", "顧客重複テスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	_, err := db.Exec(`UPDATE tenant_booking_settings SET max_active_reservations = 10 WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)

	r := newResvRouterDB(t, db, fixedResvNow)
	mkBody := func(email, idemKey, timeStr string) map[string]interface{} {
		return map[string]interface{}{
			"menuIds": []string{menuID}, "date": "2027-01-08", "time": timeStr,
			"totalMinutes": 60, "totalPrice": 5500,
			"lastNameKana": "テスト", "firstNameKana": "タロウ",
			"phone": "09000000000", "email": email,
			"contactMethod": "email", "visitType": "first", "requestNote": "",
			"idempotencyKey": idemKey,
		}
	}

	w1 := doPostReserve(t, r, "cust-dup", mkBody("first@example.com", "00000000-0000-0000-0000-000000000061", "10:00"))
	require.Equal(t, http.StatusCreated, w1.Code)

	w2 := doPostReserve(t, r, "cust-dup", mkBody("second@example.com", "00000000-0000-0000-0000-000000000062", "11:00"))
	require.Equal(t, http.StatusCreated, w2.Code)

	var custCount int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM customers WHERE tenant_id = $1`, tenantID).Scan(&custCount))
	assert.Equal(t, 1, custCount)

	var custEmail *string
	require.NoError(t, db.QueryRow(`SELECT email FROM customers WHERE tenant_id = $1`, tenantID).Scan(&custEmail))
	require.NotNil(t, custEmail)
	assert.Equal(t, "first@example.com", *custEmail)

	var guestEmail string
	require.NoError(t, db.QueryRow(
		`SELECT guest_email FROM reservations WHERE tenant_id = $1 AND idempotency_key = $2`,
		tenantID, "00000000-0000-0000-0000-000000000062",
	).Scan(&guestEmail))
	assert.Equal(t, "second@example.com", guestEmail)
}

// test 7: same phone + different kana → different customer; different tenant → different customer
func TestCreateReservation_CustomerSeparation(t *testing.T) {
	db := newResvDB(t)
	tenantAID := setupResvTenantDB(t, db, "cust-sep-a", "店舗A")
	tenantBID := setupResvTenantDB(t, db, "cust-sep-b", "店舗B")
	insertActiveStaff(t, db, tenantAID, "スタッフA")
	insertActiveStaff(t, db, tenantBID, "スタッフB")
	menuAID := insertMenuRow(t, db, tenantAID, "60分", 5500, 60)
	menuBID := insertMenuRow(t, db, tenantBID, "60分", 5500, 60)

	_, err := db.Exec(`UPDATE tenant_booking_settings SET max_active_reservations = 10 WHERE tenant_id = $1`, tenantAID)
	require.NoError(t, err)

	r := newResvRouterDB(t, db, fixedResvNow)
	mkBody := func(slug, menuID, lastKana, email, idemKey, timeStr string) *httptest.ResponseRecorder {
		body := map[string]interface{}{
			"menuIds": []string{menuID}, "date": "2027-01-08", "time": timeStr,
			"totalMinutes": 60, "totalPrice": 5500,
			"lastNameKana": lastKana, "firstNameKana": "タロウ",
			"phone": "09000000000", "email": email,
			"contactMethod": "email", "visitType": "first", "requestNote": "",
			"idempotencyKey": idemKey,
		}
		return doPostReserve(t, r, slug, body)
	}

	w1 := mkBody("cust-sep-a", menuAID, "ヤマダ", "a@example.com", "00000000-0000-0000-0000-000000000071", "10:00")
	require.Equal(t, http.StatusCreated, w1.Code)

	w2 := mkBody("cust-sep-a", menuAID, "スズキ", "a2@example.com", "00000000-0000-0000-0000-000000000072", "11:00")
	require.Equal(t, http.StatusCreated, w2.Code)

	var custCountA int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM customers WHERE tenant_id = $1`, tenantAID).Scan(&custCountA))
	assert.Equal(t, 2, custCountA)

	w3 := mkBody("cust-sep-b", menuBID, "ヤマダ", "b@example.com", "00000000-0000-0000-0000-000000000073", "10:00")
	require.Equal(t, http.StatusCreated, w3.Code)

	var custCountB int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM customers WHERE tenant_id = $1`, tenantBID).Scan(&custCountB))
	assert.Equal(t, 1, custCountB)
}

// test 8: only future confirmed bookings of the same customer count toward the limit
func TestCreateReservation_LimitReached(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "limit-test", "上限テスト")
	staffID := insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	_, err := db.Exec(`UPDATE tenant_booking_settings SET max_active_reservations = 1 WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)

	insertCustomer := func(nameKana, phone string) string {
		var id string
		require.NoError(t, db.QueryRow(
			`INSERT INTO customers (tenant_id, name_kana, phone_number, email) VALUES ($1, $2, $3, 'test@example.com') RETURNING id`,
			tenantID, nameKana, phone,
		).Scan(&id))
		return id
	}
	custID := insertCustomer("テスト タロウ", "09000000000")
	otherID := insertCustomer("テスト ジロウ", "09000000001")
	jan := func(day, hour int) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, resvJST) }

	// None of these count: past, cancelled, blocked time, another customer
	insertWebBooking(t, db, tenantID, staffID, custID, jan(6, 10), jan(6, 11),
		"テスト タロウ", "09000000000", "test@example.com", "00000000-0000-0000-0000-000000000080")
	cancelled := insertWebBooking(t, db, tenantID, staffID, custID, jan(9, 10), jan(9, 11),
		"テスト タロウ", "09000000000", "test@example.com", "00000000-0000-0000-0000-000000000081")
	_, err = db.Exec(`UPDATE reservations SET status = 'cancelled', cancelled_at = now(), cancelled_by = 'customer' WHERE id = $1`, cancelled)
	require.NoError(t, err)
	insertBlockReservation(t, db, tenantID, staffID, jan(9, 13), jan(9, 14))
	insertWebBooking(t, db, tenantID, staffID, otherID, jan(9, 15), jan(9, 16),
		"テスト ジロウ", "09000000001", "test@example.com", "00000000-0000-0000-0000-000000000082")

	r := newResvRouterDB(t, db, fixedResvNow)
	w := doPostReserve(t, r, "limit-test", resvBody(menuID, "14:00", "00000000-0000-0000-0000-000000000083"))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	w = doPostReserve(t, r, "limit-test", resvBody(menuID, "16:00", "00000000-0000-0000-0000-000000000084"))
	require.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"limit reached"}`, w.Body.String())
}

// test 9: a failure after the customer was saved leaves nothing behind, and
// neither the response nor the log shows what the customer typed
func TestCreateReservation_RollbackOnFailure(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "rollback-test", "ロールバックテスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	// Make the last step fail with a message that contains personal data
	_, err := db.Exec(`
		CREATE FUNCTION fail_item() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'failed for テスト タロウ 09000000000 test@example.com'; END $$;
		CREATE TRIGGER fail_item BEFORE INSERT ON reservation_items FOR EACH ROW EXECUTE FUNCTION fail_item()`)
	require.NoError(t, err)

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	r := newResvRouterDB(t, db, fixedResvNow)
	w := doPostReserve(t, r, "rollback-test", resvBody(menuID, "10:00", "00000000-0000-0000-0000-000000000090"))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal error"}`, w.Body.String())

	assert.Contains(t, logged.String(), "SQLSTATE P0001")
	for _, private := range []string{"テスト", "09000000000", "test@example.com"} {
		assert.NotContains(t, logged.String(), private)
	}
	for _, table := range []string{"customers", "reservations", "reservation_items"} {
		var cnt int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM `+table).Scan(&cnt))
		assert.Equal(t, 0, cnt, table)
	}
}

// test 10: idempotency
func TestCreateReservation_Idempotency(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "idem-test", "冪等テスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "ワンカラー", 5500, 60)

	tenantBID := setupResvTenantDB(t, db, "idem-test-b", "店舗B")
	insertActiveStaff(t, db, tenantBID, "スタッフB")
	menuBID := insertMenuRow(t, db, tenantBID, "60分B", 3300, 60)

	r := newResvRouterDB(t, db, fixedResvNow)
	idemKey := "00000000-0000-0000-0000-0000000000a0"

	mkBody := func(slug, mID string, totalMinutes, totalPrice int) map[string]interface{} {
		return map[string]interface{}{
			"menuIds": []string{mID}, "date": "2027-01-08", "time": "10:00",
			"totalMinutes": totalMinutes, "totalPrice": totalPrice,
			"lastNameKana": "テスト", "firstNameKana": "タロウ",
			"phone": "09000000000", "email": "test@example.com",
			"contactMethod": "email", "visitType": "first", "requestNote": "",
			"idempotencyKey": idemKey,
		}
	}

	w1 := doPostReserve(t, r, "idem-test", mkBody("idem-test", menuID, 60, 5500))
	require.Equal(t, http.StatusCreated, w1.Code, w1.Body.String())

	// Change menu price and name in DB
	_, err := db.Exec(`UPDATE menus SET price = 9999, name = '変更後' WHERE id = $1`, menuID)
	require.NoError(t, err)

	// Second call → 200, original content
	w2 := doPostReserve(t, r, "idem-test", mkBody("idem-test", menuID, 60, 5500))
	require.Equal(t, http.StatusOK, w2.Code, w2.Body.String())

	var resp1, resp2 map[string]interface{}
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &resp1))
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &resp2))
	assert.Equal(t, resp1, resp2)
	assert.Contains(t, w2.Body.String(), "ワンカラー")

	var cnt int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM reservations WHERE tenant_id = $1`, tenantID).Scan(&cnt))
	assert.Equal(t, 1, cnt)

	// Same idem key in different tenant → independent
	w3 := doPostReserve(t, r, "idem-test-b", mkBody("idem-test-b", menuBID, 60, 3300))
	require.Equal(t, http.StatusCreated, w3.Code, w3.Body.String())
}

// ============================================================
// 同時テスト 11-14
// ============================================================

// test 11: 20 goroutines × same slot, 2-staff → exactly 2 succeed
func TestCreateReservation_Concurrent_SlotContention(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "conc-slot", "スロット競合")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	insertActiveStaff(t, db, tenantID, "スタッフ2")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	r := newResvRouterDB(t, db, fixedResvNow)

	const n = 20
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := map[string]interface{}{
				"menuIds": []string{menuID}, "date": "2027-01-08", "time": "10:00",
				"totalMinutes": 60, "totalPrice": 5500,
				"lastNameKana": "テスト", "firstNameKana": fmt.Sprintf("ユーザー%c", rune('ア'+i)),
				"phone":         fmt.Sprintf("090%08d", i),
				"email":         fmt.Sprintf("user%d@example.com", i),
				"contactMethod": "email", "visitType": "first", "requestNote": "",
				"idempotencyKey": fmt.Sprintf("11000000-0000-0000-0000-%012d", i),
			}
			results[i] = doPostReserve(t, r, "conc-slot", body)
		}(i)
	}
	wg.Wait()

	assert.Equal(t, map[string]int{"201": 2, "409 slot unavailable": 18}, countResults(results))

	var cnt int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM reservations WHERE tenant_id = $1`, tenantID).Scan(&cnt))
	assert.Equal(t, 2, cnt)
}

// test 12: same idem key × 10 goroutines → 1 reservation, 1×201, 9×200
func TestCreateReservation_Concurrent_Idempotency(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "conc-idem", "冪等同時")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	r := newResvRouterDB(t, db, fixedResvNow)
	idemKey := "22000000-0000-0000-0000-000000000001"

	const n = 10
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := map[string]interface{}{
				"menuIds": []string{menuID}, "date": "2027-01-08", "time": "10:00",
				"totalMinutes": 60, "totalPrice": 5500,
				"lastNameKana": "テスト", "firstNameKana": "タロウ",
				"phone": "09000000000", "email": "test@example.com",
				"contactMethod": "email", "visitType": "first", "requestNote": "",
				"idempotencyKey": idemKey,
			}
			w := doPostReserve(t, r, "conc-idem", body)
			codes[i] = w.Code
		}(i)
	}
	wg.Wait()

	created, ok200 := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusOK:
			ok200++
		}
	}
	assert.Equal(t, 1, created)
	assert.Equal(t, 9, ok200)

	var cnt int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM reservations WHERE tenant_id = $1`, tenantID).Scan(&cnt))
	assert.Equal(t, 1, cnt)
}

// test 13: limit=1, same person, 5 slots → 1 succeeds, rest limit reached
func TestCreateReservation_Concurrent_LimitReached(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "conc-limit", "上限同時")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	_, err := db.Exec(`UPDATE tenant_booking_settings SET max_active_reservations = 1 WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)

	r := newResvRouterDB(t, db, fixedResvNow)
	slots := []string{"10:00", "11:00", "12:00", "13:00", "14:00"}

	const n = 5
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := map[string]interface{}{
				"menuIds": []string{menuID}, "date": "2027-01-08", "time": slots[i],
				"totalMinutes": 60, "totalPrice": 5500,
				"lastNameKana": "テスト", "firstNameKana": "タロウ",
				"phone": "09000000000", "email": "test@example.com",
				"contactMethod": "email", "visitType": "first", "requestNote": "",
				"idempotencyKey": fmt.Sprintf("33000000-0000-0000-0000-%012d", i),
			}
			results[i] = doPostReserve(t, r, "conc-limit", body)
		}(i)
	}
	wg.Wait()

	assert.Equal(t, map[string]int{"201": 1, "409 limit reached": 4}, countResults(results))
}

// test 14: locking tenant A does not block tenant B's reservation
func TestCreateReservation_Concurrent_TenantIsolation(t *testing.T) {
	db := newResvDB(t)
	tenantAID := setupResvTenantDB(t, db, "iso-a", "店舗A")
	tenantBID := setupResvTenantDB(t, db, "iso-b", "店舗B")
	insertActiveStaff(t, db, tenantAID, "スタッフA")
	insertActiveStaff(t, db, tenantBID, "スタッフB")
	menuBID := insertMenuRow(t, db, tenantBID, "60分", 5500, 60)

	// Hold lock on tenant A's settings for the duration of this subtest
	lockTx, err := db.Begin()
	require.NoError(t, err)
	defer lockTx.Rollback() //nolint

	_, err = lockTx.Exec("SET LOCAL lock_timeout = '5s'")
	require.NoError(t, err)
	var dummy string
	require.NoError(t, lockTx.QueryRow(
		`SELECT tenant_id::text FROM tenant_booking_settings WHERE tenant_id = $1 FOR UPDATE`, tenantAID,
	).Scan(&dummy))

	r := newResvRouterDB(t, db, fixedResvNow)
	body := map[string]interface{}{
		"menuIds": []string{menuBID}, "date": "2027-01-08", "time": "10:00",
		"totalMinutes": 60, "totalPrice": 5500,
		"lastNameKana": "テスト", "firstNameKana": "タロウ",
		"phone": "09000000000", "email": "test@example.com",
		"contactMethod": "email", "visitType": "first", "requestNote": "",
		"idempotencyKey": "44000000-0000-0000-0000-000000000001",
	}

	start := time.Now()
	w := doPostReserve(t, r, "iso-b", body)
	elapsed := time.Since(start)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Less(t, elapsed, 2*time.Second, "tenant B should not be blocked by tenant A's lock")
}

// test 15: waiting too long is reported as "busy", not as an internal error
func TestCreateReservation_Busy(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "busy", "混雑")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	lockTx, err := db.Begin()
	require.NoError(t, err)
	defer lockTx.Rollback() //nolint
	_, err = lockTx.Exec(`SELECT 1 FROM tenant_booking_settings WHERE tenant_id = $1 FOR UPDATE`, tenantID)
	require.NoError(t, err)

	t.Run("ロック待ちの上限", func(t *testing.T) {
		r := newResvRouterDB(t, db, fixedResvNow)
		w := doPostReserve(t, r, "busy", resvBody(menuID, "10:00", "55000000-0000-0000-0000-000000000001"))
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.JSONEq(t, `{"error":"busy"}`, w.Body.String())
	})
	t.Run("処理全体の期限", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		_, _, err := repository.NewPublicRepository(db).CreateReservation(ctx, model.CreateReservationInput{TenantID: tenantID}, fixedResvNow)
		assert.ErrorIs(t, err, repository.ErrBusy)
	})
}

// test 16: the database itself refuses an overlap that the lock did not cover
// (for example a time blocked by hand at the same moment)
func TestCreateReservation_OverlapRefusedByDatabase(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "overlap", "重なり")
	staffID := insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	// Not committed yet, so the availability check cannot see it
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback() //nolint
	_, err = tx.Exec(`INSERT INTO reservations (tenant_id, staff_id, kind, source, status, start_at, end_at)
		VALUES ($1, $2, 'block', 'owner', 'confirmed', $3, $4)`, tenantID, staffID,
		time.Date(2027, 1, 8, 10, 30, 0, 0, resvJST), time.Date(2027, 1, 8, 11, 30, 0, 0, resvJST))
	require.NoError(t, err)

	r := newResvRouterDB(t, db, fixedResvNow)
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		done <- doPostReserve(t, r, "overlap", resvBody(menuID, "10:00", "66000000-0000-0000-0000-000000000001"))
	}()
	// Commit once the reservation is waiting for this transaction
	waitForLock(t, db, "INSERT INTO reservations")
	require.NoError(t, tx.Commit())

	w := <-done
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"slot unavailable"}`, w.Body.String())
}

// test 17: the limit holds even if the database defaults to a stricter isolation level
func TestCreateReservation_Concurrent_IsolationLevel(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "isolation", "分離レベル")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	_, err := db.Exec(`UPDATE tenant_booking_settings SET max_active_reservations = 1`)
	require.NoError(t, err)

	strict := openTestDB(t)
	defer strict.Close()
	strict.SetMaxOpenConns(5)
	conns := make([]*sql.Conn, 5)
	for i := range conns {
		conns[i], err = strict.Conn(context.Background())
		require.NoError(t, err)
		_, err = conns[i].ExecContext(context.Background(), `SET default_transaction_isolation = 'repeatable read'`)
		require.NoError(t, err)
	}
	strict.SetMaxIdleConns(5)
	for _, conn := range conns {
		require.NoError(t, conn.Close())
	}

	r := newResvRouterDB(t, strict, fixedResvNow)
	results := make([]*httptest.ResponseRecorder, 5)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = doPostReserve(t, r, "isolation",
				resvBody(menuID, fmt.Sprintf("%d:00", 10+i), fmt.Sprintf("77000000-0000-0000-0000-%012d", i)))
		}()
	}
	wg.Wait()
	assert.Equal(t, map[string]int{"201": 1, "409 limit reached": 4}, countResults(results))
}

// test 18: a tenant deleted while the reservation waits for the lock gets no reservation
func TestCreateReservation_TenantDeletedWhileWaiting(t *testing.T) {
	db := newResvDB(t)
	tenantID := setupResvTenantDB(t, db, "deleted", "削除")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback() //nolint
	_, err = tx.Exec(`SELECT 1 FROM tenant_booking_settings WHERE tenant_id = $1 FOR UPDATE`, tenantID)
	require.NoError(t, err)
	_, err = tx.Exec(`UPDATE tenants SET deleted_at = now() WHERE id = $1`, tenantID)
	require.NoError(t, err)

	r := newResvRouterDB(t, db, fixedResvNow)
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		done <- doPostReserve(t, r, "deleted", resvBody(menuID, "10:00", "88000000-0000-0000-0000-000000000001"))
	}()
	waitForLock(t, db, "FROM tenant_booking_settings")
	require.NoError(t, tx.Commit())

	w := <-done
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	var cnt int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM reservations`).Scan(&cnt))
	assert.Equal(t, 0, cnt)
}

// ---------- 担当者の指名 ----------

// insertStaffOrdered inserts active staff; a smaller offset means registered earlier.
func insertStaffOrdered(t *testing.T, db *sql.DB, tenantID, name string, offset int) string {
	t.Helper()
	var id string
	require.NoError(t, db.QueryRow(`
		INSERT INTO staff (tenant_id, name, is_active, created_at)
		VALUES ($1, $2, true, now() + $3 * interval '1 second') RETURNING id
	`, tenantID, name, offset).Scan(&id))
	return id
}

// nominateEnv is one shop with 花子 (registered first) and 葉子, and one 60 minute menu.
type nominateEnv struct {
	db                                 *sql.DB
	r                                  *gin.Engine
	tenantID, hanakoID, yokoID, menuID string
	requests                           int
}

func newNominateEnv(t *testing.T) *nominateEnv {
	t.Helper()
	db := newResvDB(t)
	e := &nominateEnv{db: db, r: newResvRouterDB(t, db, fixedResvNow)}
	e.tenantID = setupResvTenantDB(t, db, "nominate", "指名")
	e.hanakoID = insertStaffOrdered(t, db, e.tenantID, "花子", 0)
	e.yokoID = insertStaffOrdered(t, db, e.tenantID, "葉子", 1)
	e.menuID = insertMenuRow(t, db, e.tenantID, "60分", 5500, 60)
	return e
}

// body is a request of a new customer. staffID nil leaves the field out.
func (e *nominateEnv) body(start string, staffID any) map[string]any {
	e.requests++
	b := resvBody(e.menuID, start, fmt.Sprintf("99000000-0000-0000-0000-%012d", e.requests))
	b["phone"] = fmt.Sprintf("090%08d", e.requests)
	if staffID != nil {
		b["staffId"] = staffID
	}
	return b
}

func (e *nominateEnv) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := e.db.Exec(query, args...)
	require.NoError(t, err)
}

// chosenBy returns "phone=staff" of each booking.
func (e *nominateEnv) chosenBy(t *testing.T) string {
	t.Helper()
	var s string
	require.NoError(t, e.db.QueryRow(`
		SELECT coalesce(string_agg(r.guest_phone || '=' || s.name, ' ' ORDER BY r.guest_phone), '')
		FROM reservations r JOIN staff s ON s.id = r.staff_id
		WHERE r.kind = 'booking'
	`).Scan(&s))
	return s
}

// saved returns "staff/is_nominated" of each booking, and the number of customers.
func (e *nominateEnv) saved(t *testing.T) (string, int) {
	t.Helper()
	var bookings string
	var customers int
	require.NoError(t, e.db.QueryRow(`
		SELECT coalesce(string_agg(s.name || '/' || r.is_nominated, ' ' ORDER BY r.start_at, s.name), ''),
			(SELECT count(*) FROM customers)
		FROM reservations r JOIN staff s ON s.id = r.staff_id
		WHERE r.kind = 'booking'
	`).Scan(&bookings, &customers))
	return bookings, customers
}

// reserved returns "staff/isNominated" of the response.
func reserved(t *testing.T, w *httptest.ResponseRecorder, status int) string {
	t.Helper()
	require.Equal(t, status, w.Code, w.Body.String())
	var resp struct {
		Reservation model.ReservationInfo `json:"reservation"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return fmt.Sprintf("%s/%t", resp.Reservation.StaffName, resp.Reservation.IsNominated)
}

func TestCreateReservation_Nominated(t *testing.T) {
	e := newNominateEnv(t)

	// both are free: 葉子 only when she is chosen
	assert.Equal(t, "葉子/true", reserved(t, doPostReserve(t, e.r, "nominate", e.body("10:00", e.yokoID)), http.StatusCreated))
	assert.Equal(t, "花子/false", reserved(t, doPostReserve(t, e.r, "nominate", e.body("11:00", nil)), http.StatusCreated))
	withNull := e.body("12:00", nil)
	withNull["staffId"] = nil
	assert.Equal(t, "花子/false", reserved(t, doPostReserve(t, e.r, "nominate", withNull), http.StatusCreated))
	assert.Equal(t, "花子/true", reserved(t, doPostReserve(t, e.r, "nominate", e.body("13:00", e.hanakoID)), http.StatusCreated))

	bookings, _ := e.saved(t)
	assert.Equal(t, "葉子/true 花子/false 花子/false 花子/true", bookings)
}

// The nominated person is never replaced, even if someone else is free.
func TestCreateReservation_NominatedBusy(t *testing.T) {
	e := newNominateEnv(t)
	start := time.Date(2027, 1, 8, 10, 0, 0, 0, resvJST)
	insertBlockReservation(t, e.db, e.tenantID, e.hanakoID, start, start.Add(time.Hour))

	w := doPostReserve(t, e.r, "nominate", e.body("10:30", strings.ToUpper(e.hanakoID)))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"slot unavailable"}`, w.Body.String())
	bookings, customers := e.saved(t)
	assert.Empty(t, bookings)
	assert.Zero(t, customers)

	assert.Equal(t, "葉子/true", reserved(t, doPostReserve(t, e.r, "nominate", e.body("10:30", e.yokoID)), http.StatusCreated))
}

// unavailableStaff returns people who cannot be nominated at the tenant.
func unavailableStaff(t *testing.T, db *sql.DB, tenantID, otherTenantID string) map[string]string {
	t.Helper()
	deletedID := insertActiveStaff(t, db, tenantID, "削除済み")
	_, err := db.Exec(`UPDATE staff SET deleted_at = now() WHERE id = $1`, deletedID)
	require.NoError(t, err)
	return map[string]string{
		"停止中":   insertInactiveStaff(t, db, tenantID, "停止中"),
		"削除済み":  deletedID,
		"他店":    insertActiveStaff(t, db, otherTenantID, "他店"),
		"存在しない": "00000000-0000-0000-0000-000000000099",
	}
}

func TestCreateReservation_NominatedUnavailable(t *testing.T) {
	e := newNominateEnv(t)
	otherTenantID := setupResvTenantDB(t, e.db, "other", "他店")
	check := func(name, staffID string) {
		t.Helper()
		w := doPostReserve(t, e.r, "nominate", e.body("10:00", staffID))
		assert.Equal(t, http.StatusConflict, w.Code, name)
		assert.JSONEq(t, `{"error":"staff unavailable"}`, w.Body.String(), name)
	}
	for name, staffID := range unavailableStaff(t, e.db, e.tenantID, otherTenantID) {
		check(name, staffID)
	}

	// a stopped menu is reported first
	stopped := insertInactiveStaff(t, e.db, e.tenantID, "停止中2")
	e.exec(t, `UPDATE menus SET is_active = false WHERE id = $1`, e.menuID)
	w := doPostReserve(t, e.r, "nominate", e.body("10:00", stopped))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"menu changed"}`, w.Body.String())
	e.exec(t, `UPDATE menus SET is_active = true WHERE id = $1`, e.menuID)

	e.exec(t, `UPDATE tenant_booking_settings SET is_staff_selection_enabled = false WHERE tenant_id = $1`, e.tenantID)
	check("設定オフ", e.yokoID)
	bookings, customers := e.saved(t)
	assert.Empty(t, bookings)
	assert.Zero(t, customers)
	assert.Equal(t, "花子/false", reserved(t, doPostReserve(t, e.r, "nominate", e.body("10:00", nil)), http.StatusCreated))
}

func TestCreateReservation_NominatedInvalid(t *testing.T) {
	e := newNominateEnv(t)
	check := func(b map[string]any, want string) {
		t.Helper()
		w := doPostReserve(t, e.r, "nominate", b)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.JSONEq(t, `{"error":"invalid request","fields":`+want+`}`, w.Body.String())
	}
	for _, v := range []any{"", "x", 123, true, []string{e.yokoID}} {
		check(e.body("10:00", v), `["staffId"]`)
	}
	b := e.body("10:00", "x")
	b["menuIds"], b["date"] = []string{}, "x"
	check(b, `["menuIds","staffId","date"]`)
}

func TestCreateReservation_NominatedWhileWaiting(t *testing.T) {
	for name, update := range map[string]string{
		"停止された":     `UPDATE staff SET is_active = false WHERE tenant_id = $1 AND name = '葉子'`,
		"設定がオフになった": `UPDATE tenant_booking_settings SET is_staff_selection_enabled = false WHERE tenant_id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			e := newNominateEnv(t)
			tx, err := e.db.Begin()
			require.NoError(t, err)
			defer tx.Rollback() //nolint
			_, err = tx.Exec(`SELECT 1 FROM tenant_booking_settings WHERE tenant_id = $1 FOR UPDATE`, e.tenantID)
			require.NoError(t, err)

			body := e.body("10:00", e.yokoID)
			done := make(chan *httptest.ResponseRecorder)
			go func() { done <- doPostReserve(t, e.r, "nominate", body) }()
			waitForLock(t, e.db, "FROM tenant_booking_settings")
			_, err = tx.Exec(update, e.tenantID)
			require.NoError(t, err)
			require.NoError(t, tx.Commit())

			w := <-done
			assert.Equal(t, http.StatusConflict, w.Code)
			assert.JSONEq(t, `{"error":"staff unavailable"}`, w.Body.String())
			bookings, customers := e.saved(t)
			assert.Empty(t, bookings)
			assert.Zero(t, customers)
		})
	}
}

func TestCreateReservation_Concurrent_Nominated(t *testing.T) {
	// postAll sends one request for each person at the same time.
	postAll := func(e *nominateEnv, staffIDs ...string) map[string]int {
		results := make([]*httptest.ResponseRecorder, len(staffIDs))
		var wg sync.WaitGroup
		for i, staffID := range staffIDs {
			body := e.body("10:00", staffID)
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i] = doPostReserve(t, e.r, "nominate", body)
			}()
		}
		wg.Wait()
		return countResults(results)
	}

	t.Run("同じ人", func(t *testing.T) {
		e := newNominateEnv(t)
		got := postAll(e, e.hanakoID, e.hanakoID, e.hanakoID, e.hanakoID, e.hanakoID)
		assert.Equal(t, map[string]int{"201": 1, "409 slot unavailable": 4}, got)
		bookings, customers := e.saved(t)
		assert.Equal(t, "花子/true", bookings)
		assert.Equal(t, 1, customers)
	})
	t.Run("別の人", func(t *testing.T) {
		e := newNominateEnv(t)
		assert.Equal(t, map[string]int{"201": 2}, postAll(e, e.hanakoID, e.yokoID))
		assert.Equal(t, "09000000001=花子 09000000002=葉子", e.chosenBy(t)) // in the order of postAll
	})
}

// The first result is returned whatever staffId the second request has.
func TestCreateReservation_NominatedSentTwice(t *testing.T) {
	e := newNominateEnv(t)
	first := e.body("10:00", e.yokoID)
	w := doPostReserve(t, e.r, "nominate", first)
	require.Equal(t, "葉子/true", reserved(t, w, http.StatusCreated))
	e.exec(t, `UPDATE staff SET is_active = false WHERE id = $1`, e.yokoID)

	for _, staffID := range []any{e.yokoID, e.hanakoID, nil} {
		first["staffId"] = staffID
		again := doPostReserve(t, e.r, "nominate", first)
		assert.Equal(t, http.StatusOK, again.Code)
		assert.JSONEq(t, w.Body.String(), again.Body.String())
	}
	bookings, _ := e.saved(t)
	assert.Equal(t, "葉子/true", bookings)
}

func TestAdminReservations_ShowNominated(t *testing.T) {
	e := newAdminResvEnv(t)
	body := resvBody(e.menuID, "10:00", "99000000-0000-0000-0000-000000000001")
	body["staffId"] = e.staffID
	reserved(t, doPostReserve(t, newResvRouterDB(t, e.db, fixedResvNow), "shop", body), http.StatusCreated)

	list := e.list(t, e.router(fixedResvNow(), false), "?from=2027-01-08").Reservations
	require.Len(t, list, 1)
	assert.True(t, list[0].IsNominated)
}
