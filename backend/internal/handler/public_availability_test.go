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
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gitksusa/salon-reserve/backend/internal/handler"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

// fixedAvailNow returns 2027-01-06T15:30Z = JST 2027-01-07 00:30.
var fixedAvailNow = func() time.Time {
	return time.Date(2027, 1, 6, 15, 30, 0, 0, time.UTC)
}

var availJST = time.FixedZone("Asia/Tokyo", 9*60*60)

func newAvailRouter(db *sql.DB, nowFn func() time.Time) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	publicRepo := repository.NewPublicRepository(db)
	publicH := handler.NewPublicHandler(publicRepo, nowFn)
	r.GET("/api/public/tenants/:slug/availability", publicH.GetAvailability)
	return r
}

func setupAvailTenant(t *testing.T, db *sql.DB, slug, name string) string {
	t.Helper()
	tenantID := insertTenant(t, db, slug, name)
	_, err := db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID)
	require.NoError(t, err)
	return tenantID
}

func insertActiveStaff(t *testing.T, db *sql.DB, tenantID, name string) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO staff (tenant_id, name, is_active) VALUES ($1, $2, true) RETURNING id`,
		tenantID, name,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func insertInactiveStaff(t *testing.T, db *sql.DB, tenantID, name string) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO staff (tenant_id, name, is_active) VALUES ($1, $2, false) RETURNING id`,
		tenantID, name,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func insertMenuRow(t *testing.T, db *sql.DB, tenantID, name string, price, duration int) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO menus (tenant_id, name, price, duration_minutes, is_active) VALUES ($1, $2, $3, $4, true) RETURNING id`,
		tenantID, name, price, duration,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func insertCustomerRow(t *testing.T, db *sql.DB, tenantID, nameKana string) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO customers (tenant_id, name_kana) VALUES ($1, $2) RETURNING id`,
		tenantID, nameKana,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func insertBlockReservation(t *testing.T, db *sql.DB, tenantID, staffID string, startAt, endAt time.Time) string {
	t.Helper()
	var id string
	err := db.QueryRow(`
		INSERT INTO reservations (tenant_id, staff_id, kind, source, status, start_at, end_at)
		VALUES ($1, $2, 'block', 'owner', 'confirmed', $3, $4) RETURNING id`,
		tenantID, staffID, startAt, endAt,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func insertBookingReservation(t *testing.T, db *sql.DB, tenantID, staffID, customerID string, startAt, endAt time.Time) string {
	t.Helper()
	var id string
	err := db.QueryRow(`
		INSERT INTO reservations (tenant_id, staff_id, customer_id, kind, source, status, start_at, end_at)
		VALUES ($1, $2, $3, 'booking', 'owner', 'confirmed', $4, $5) RETURNING id`,
		tenantID, staffID, customerID, startAt, endAt,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func doAvailGet(t *testing.T, r *gin.Engine, slug, query string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/tenants/"+slug+"/availability"+query, nil))
	return w
}

// test 1: response shape matches spec exactly; days == 7
func TestAvailability_Shape(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := setupAvailTenant(t, db, "shape-salon", "形テスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分コース", 5500, 60)

	r := newAvailRouter(db, fixedAvailNow)
	w := doAvailGet(t, r, "shape-salon", "?menuId="+menuID)
	require.Equal(t, http.StatusOK, w.Code)

	// Strict decode: unknown fields must not be present in top-level.
	dec := json.NewDecoder(strings.NewReader(w.Body.String()))
	dec.DisallowUnknownFields()
	var resp struct {
		From         string `json:"from"`
		TotalMinutes int    `json:"totalMinutes"`
		TotalPrice   int    `json:"totalPrice"`
		Days         []struct {
			Date    string `json:"date"`
			Weekday int    `json:"weekday"`
			Slots   []struct {
				Time   string `json:"time"`
				Status string `json:"status"`
			} `json:"slots"`
		} `json:"days"`
	}
	require.NoError(t, dec.Decode(&resp))

	// Top-level keys exactly
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	assert.ElementsMatch(t, []string{"from", "totalMinutes", "totalPrice", "days"}, keys(raw))

	assert.Equal(t, "2027-01-07", resp.From)
	assert.Equal(t, 60, resp.TotalMinutes)
	assert.Equal(t, 5500, resp.TotalPrice)
	require.Len(t, resp.Days, 7)

	// Day 1 is a Thursday (weekday=4)
	assert.Equal(t, "2027-01-07", resp.Days[0].Date)
	assert.Equal(t, 4, resp.Days[0].Weekday)
	// 18 slots: 10:00-18:30 at 30-min intervals
	assert.Len(t, resp.Days[0].Slots, 18)
	assert.Equal(t, "10:00", resp.Days[0].Slots[0].Time)
	assert.Equal(t, "18:30", resp.Days[0].Slots[17].Time)

	// Cache-Control header
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
}

// test 2: two menus sum to 150 min and 12,100 yen
func TestAvailability_MenuSums(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := setupAvailTenant(t, db, "sum-salon", "合計テスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuA := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	menuB := insertMenuRow(t, db, tenantID, "90分", 6600, 90)

	r := newAvailRouter(db, fixedAvailNow)
	w := doAvailGet(t, r, "sum-salon", "?menuId="+menuA+"&menuId="+menuB)
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		TotalMinutes int `json:"totalMinutes"`
		TotalPrice   int `json:"totalPrice"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 150, resp.TotalMinutes)
	assert.Equal(t, 12100, resp.TotalPrice)
}

// test 3: booking and block block slots; cancelled and deleted_at do not
func TestAvailability_ReservationStatus(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := setupAvailTenant(t, db, "resv-salon", "予約状態テスト")
	staffAID := insertActiveStaff(t, db, tenantID, "スタッフA")
	staffBID := insertActiveStaff(t, db, tenantID, "スタッフB")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	// 2027-01-08 (day 2 in window) 10:00-11:00 JST
	slot0108 := time.Date(2027, 1, 8, 10, 0, 0, 0, availJST)
	slotEnd0108 := time.Date(2027, 1, 8, 11, 0, 0, 0, availJST)

	r := newAvailRouter(db, fixedAvailNow)

	findSlot := func(resp json.RawMessage, date, slotTime string) string {
		t.Helper()
		var body struct {
			Days []struct {
				Date  string `json:"date"`
				Slots []struct {
					Time   string `json:"time"`
					Status string `json:"status"`
				} `json:"slots"`
			} `json:"days"`
		}
		require.NoError(t, json.Unmarshal(resp, &body))
		for _, d := range body.Days {
			if d.Date == date {
				for _, s := range d.Slots {
					if s.Time == slotTime {
						return s.Status
					}
				}
			}
		}
		t.Fatalf("slot %s %s not found", date, slotTime)
		return ""
	}

	getBody := func() json.RawMessage {
		w := doAvailGet(t, r, "resv-salon", "?menuId="+menuID)
		require.Equal(t, http.StatusOK, w.Code)
		return w.Body.Bytes()
	}

	// No reservations: both staff available → available
	assert.Equal(t, "available", findSlot(getBody(), "2027-01-08", "10:00"))

	// Block confirmed: staff A busy → 1 of 2 available → few
	blockID := insertBlockReservation(t, db, tenantID, staffAID, slot0108, slotEnd0108)
	assert.Equal(t, "few", findSlot(getBody(), "2027-01-08", "10:00"))

	// Also block staff B → 0 available → full
	block2ID := insertBlockReservation(t, db, tenantID, staffBID, slot0108, slotEnd0108)
	assert.Equal(t, "full", findSlot(getBody(), "2027-01-08", "10:00"))

	// Delete block2 → back to few
	_, err := db.Exec(`UPDATE reservations SET deleted_at = now() WHERE id = $1`, block2ID)
	require.NoError(t, err)
	assert.Equal(t, "few", findSlot(getBody(), "2027-01-08", "10:00"))

	// Cancel block → back to available
	_, err = db.Exec(`UPDATE reservations SET status = 'cancelled', cancelled_at = now(), cancelled_by = 'owner' WHERE id = $1`, blockID)
	require.NoError(t, err)
	assert.Equal(t, "available", findSlot(getBody(), "2027-01-08", "10:00"))

	// Booking kind (confirmed) also blocks
	customerID := insertCustomerRow(t, db, tenantID, "テスト メイ")
	insertBookingReservation(t, db, tenantID, staffAID, customerID, slot0108, slotEnd0108)
	assert.Equal(t, "few", findSlot(getBody(), "2027-01-08", "10:00"))
}

// test 4: tenant A's reservations do not affect tenant B's availability
func TestAvailability_CrossTenant(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantAID := setupAvailTenant(t, db, "cross-a", "店舗A")
	tenantBID := setupAvailTenant(t, db, "cross-b", "店舗B")
	staffAID := insertActiveStaff(t, db, tenantAID, "スタッフA")
	insertActiveStaff(t, db, tenantBID, "スタッフB")
	menuAID := insertMenuRow(t, db, tenantAID, "60分", 5500, 60)
	menuBID := insertMenuRow(t, db, tenantBID, "60分", 5500, 60)

	// Block staff A on 2027-01-08 10:00-11:00
	slot := time.Date(2027, 1, 8, 10, 0, 0, 0, availJST)
	slotEnd := time.Date(2027, 1, 8, 11, 0, 0, 0, availJST)
	insertBlockReservation(t, db, tenantAID, staffAID, slot, slotEnd)

	r := newAvailRouter(db, fixedAvailNow)

	findSlot := func(slug, menuID, date, slotTime string) string {
		t.Helper()
		w := doAvailGet(t, r, slug, "?menuId="+menuID)
		require.Equal(t, http.StatusOK, w.Code)
		var body struct {
			Days []struct {
				Date  string `json:"date"`
				Slots []struct {
					Time   string `json:"time"`
					Status string `json:"status"`
				} `json:"slots"`
			} `json:"days"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		for _, d := range body.Days {
			if d.Date == date {
				for _, s := range d.Slots {
					if s.Time == slotTime {
						return s.Status
					}
				}
			}
		}
		t.Fatalf("slot %s %s not found", date, slotTime)
		return ""
	}

	// Tenant A: 1 active staff, busy → full
	assert.Equal(t, "full", findSlot("cross-a", menuAID, "2027-01-08", "10:00"))
	// Tenant B: 1 active staff, not busy (A's reservation does not affect B)
	assert.Equal(t, "available", findSlot("cross-b", menuBID, "2027-01-08", "10:00"))
}

// test 5: inactive staff is not counted; with 1 active staff, busy→full not few
func TestAvailability_InactiveStaff(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := setupAvailTenant(t, db, "inactive-salon", "停止スタッフテスト")
	activeID := insertActiveStaff(t, db, tenantID, "有効スタッフ")
	insertInactiveStaff(t, db, tenantID, "停止スタッフ")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	slot := time.Date(2027, 1, 8, 10, 0, 0, 0, availJST)
	slotEnd := time.Date(2027, 1, 8, 11, 0, 0, 0, availJST)

	r := newAvailRouter(db, fixedAvailNow)

	findSlot := func(date, slotTime string) string {
		t.Helper()
		w := doAvailGet(t, r, "inactive-salon", "?menuId="+menuID)
		require.Equal(t, http.StatusOK, w.Code)
		var body struct {
			Days []struct {
				Date  string `json:"date"`
				Slots []struct {
					Time   string `json:"time"`
					Status string `json:"status"`
				} `json:"slots"`
			} `json:"days"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		for _, d := range body.Days {
			if d.Date == date {
				for _, s := range d.Slots {
					if s.Time == slotTime {
						return s.Status
					}
				}
			}
		}
		t.Fatalf("slot not found")
		return ""
	}

	// 1 active staff, 1 inactive → activeStaffCount=1 → not few, just available
	assert.Equal(t, "available", findSlot("2027-01-08", "10:00"))

	// Block active staff → full (not few because activeStaffCount == 1)
	insertBlockReservation(t, db, tenantID, activeID, slot, slotEnd)
	assert.Equal(t, "full", findSlot("2027-01-08", "10:00"))
}

// test 6: all 400 and 404 cases
func TestAvailability_Errors(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantAID := setupAvailTenant(t, db, "err-a", "エラーテストA")
	tenantBID := setupAvailTenant(t, db, "err-b", "エラーテストB")
	menuAID := insertMenuRow(t, db, tenantAID, "60分A", 5500, 60)
	menuBID := insertMenuRow(t, db, tenantBID, "60分B", 3300, 60)
	inactiveMenuID := insertMenuRow(t, db, tenantAID, "停止メニュー", 1000, 30)
	_, err := db.Exec(`UPDATE menus SET is_active = false WHERE id = $1`, inactiveMenuID)
	require.NoError(t, err)
	deletedMenuID := insertMenuRow(t, db, tenantAID, "削除メニュー", 1000, 30)
	_, err = db.Exec(`UPDATE menus SET deleted_at = now() WHERE id = $1`, deletedMenuID)
	require.NoError(t, err)

	r := newAvailRouter(db, fixedAvailNow)

	check := func(slug, query string, want int) {
		t.Helper()
		w := doAvailGet(t, r, slug, query)
		assert.Equal(t, want, w.Code, "slug=%s query=%s", slug, query)
	}

	// --- 404 cases ---
	check("no-such-salon", "?menuId="+menuAID, 404)

	deletedTenantID := insertTenant(t, db, "deleted-err-salon", "削除済み")
	_, err = db.Exec(`UPDATE tenants SET deleted_at = now() WHERE id = $1`, deletedTenantID)
	require.NoError(t, err)
	check("deleted-err-salon", "?menuId="+menuAID, 404)

	noSettingsID := insertTenant(t, db, "no-settings-salon", "設定なし")
	_ = noSettingsID
	check("no-settings-salon", "?menuId="+menuAID, 404)

	// --- 400 cases: menu validation ---
	check("err-a", "", 400)            // no menuId
	check("err-a", "?menuId=abc", 400) // not UUID

	// 11 menuIds (valid UUIDs but not in DB)
	elevenIDs := make([]string, 11)
	for i := range elevenIDs {
		elevenIDs[i] = "menuId=" + fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1)
	}
	check("err-a", "?"+strings.Join(elevenIDs, "&"), 400)

	// duplicate
	check("err-a", "?menuId="+menuAID+"&menuId="+menuAID, 400)

	// menu doesn't exist
	check("err-a", "?menuId=00000000-0000-0000-0000-000000000001", 400)

	// inactive menu
	check("err-a", "?menuId="+inactiveMenuID, 400)

	// deleted menu
	check("err-a", "?menuId="+deletedMenuID, 400)

	// other tenant's menu (menu B belongs to err-b, not err-a)
	check("err-a", "?menuId="+menuBID, 400)

	// --- 400 cases: from validation ---
	check("err-a", "?menuId="+menuAID+"&from=not-a-date", 400)
	check("err-a", "?menuId="+menuAID+"&from=2027-02-30", 400) // invalid date
	check("err-a", "?menuId="+menuAID+"&from=2020-01-01", 400) // before today
	check("err-a", "?menuId="+menuAID+"&from=2027-03-09", 400) // today(1/7)+61 days > limit

	// All 400 responses must have same body
	w1 := doAvailGet(t, r, "err-a", "")
	w2 := doAvailGet(t, r, "err-a", "?menuId=abc")
	assert.Equal(t, w1.Body.String(), w2.Body.String())
}

// test 7: default from = today in JST; from before today → 400
func TestAvailability_FromDefault(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := setupAvailTenant(t, db, "from-salon", "fromテスト")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)

	// fixedAvailNow = 2027-01-06T15:30Z = JST 2027-01-07 00:30 → today in JST = 2027-01-07
	r := newAvailRouter(db, fixedAvailNow)

	t.Run("from省略で2027-01-07になる", func(t *testing.T) {
		w := doAvailGet(t, r, "from-salon", "?menuId="+menuID)
		require.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			From string `json:"from"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "2027-01-07", resp.From)
	})

	t.Run("from=2027-01-06は400（JSTで昨日）", func(t *testing.T) {
		w := doAvailGet(t, r, "from-salon", "?menuId="+menuID+"&from=2027-01-06")
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("from=2027-01-07は200（今日）", func(t *testing.T) {
		w := doAvailGet(t, r, "from-salon", "?menuId="+menuID+"&from=2027-01-07")
		require.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			From string `json:"from"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "2027-01-07", resp.From)
	})

	t.Run("from=2027-03-08は200（今日+60）", func(t *testing.T) {
		w := doAvailGet(t, r, "from-salon", "?menuId="+menuID+"&from=2027-03-08")
		require.Equal(t, http.StatusOK, w.Code)
	})
}

func TestAvailability_Nominated(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := setupAvailTenant(t, db, "nominate", "指名")
	hanakoID := insertStaffOrdered(t, db, tenantID, "花子", 0)
	yokoID := insertStaffOrdered(t, db, tenantID, "葉子", 1)
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	start := time.Date(2027, 1, 8, 10, 0, 0, 0, availJST)
	insertBlockReservation(t, db, tenantID, hanakoID, start, start.Add(time.Hour))
	r := newAvailRouter(db, fixedAvailNow)

	// table returns the status of every slot by "date time".
	table := func(query string) map[string]string {
		t.Helper()
		w := doAvailGet(t, r, "nominate", "?menuId="+menuID+query)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var body struct {
			Days []struct {
				Date  string `json:"date"`
				Slots []struct {
					Time   string `json:"time"`
					Status string `json:"status"`
				} `json:"slots"`
			} `json:"days"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		slots := map[string]string{}
		for _, d := range body.Days {
			for _, s := range d.Slots {
				slots[d.Date+" "+s.Time] = s.Status
			}
		}
		return slots
	}

	anyone, hanako, yoko := table(""), table("&staffId="+strings.ToUpper(hanakoID)), table("&staffId="+yokoID)
	require.Equal(t, "phone", anyone["2027-01-07 12:00"])
	require.Equal(t, "closed", anyone["2027-01-10 12:00"])
	for slot, status := range anyone {
		wantHanako, wantYoko := status, status
		if status == "few" {
			wantHanako, wantYoko = "full", "available"
		}
		assert.Equal(t, wantHanako, hanako[slot], slot)
		assert.Equal(t, wantYoko, yoko[slot], slot)
	}
	assert.Equal(t, "few", anyone["2027-01-08 10:00"])
	assert.Equal(t, "available", anyone["2027-01-08 11:00"])
	assert.Equal(t, anyone, table("&staffId="))
}

func TestAvailability_NominatedErrors(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := setupAvailTenant(t, db, "nominate", "指名")
	otherTenantID := setupAvailTenant(t, db, "other", "他店")
	staffID := insertActiveStaff(t, db, tenantID, "花子")
	menuID := insertMenuRow(t, db, tenantID, "60分", 5500, 60)
	r := newAvailRouter(db, fixedAvailNow)
	check := func(query string, status int, message string) {
		t.Helper()
		w := doAvailGet(t, r, "nominate", query)
		assert.Equal(t, status, w.Code, query)
		assert.JSONEq(t, `{"error":"`+message+`"}`, w.Body.String(), query)
	}
	menu, unknown := "?menuId="+menuID, "00000000-0000-0000-0000-000000000099"

	for _, id := range unavailableStaff(t, db, tenantID, otherTenantID) {
		check(menu+"&staffId="+id, http.StatusConflict, "staff unavailable")
	}
	for _, q := range []string{"&staffId=x", "&staffId=x;y", "&staffId=%ZZ", "&staffId=" + staffID + ";", "&staffId=" + staffID + "&staffId=" + staffID, "&staffId=&staffId=" + staffID} {
		check(menu+q, http.StatusBadRequest, "invalid request")
	}
	// when both apply, the invalid request is reported
	check("?menuId="+unknown+"&staffId="+unknown, http.StatusBadRequest, "invalid request")

	_, err := db.Exec(`UPDATE tenant_booking_settings SET is_staff_selection_enabled = false WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)
	check(menu+"&staffId="+staffID, http.StatusConflict, "staff unavailable")
}

// DB constraint test: same staff overlapping reservations are rejected (23P01)
func TestReservationExclusionConstraint(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantAID := insertTenant(t, db, "excl-a", "除外制約A")
	tenantBID := insertTenant(t, db, "excl-b", "除外制約B")

	staffAID := insertActiveStaff(t, db, tenantAID, "スタッフA")
	staffBID := insertActiveStaff(t, db, tenantAID, "スタッフB")
	staffCID := insertActiveStaff(t, db, tenantBID, "スタッフC") // different tenant

	start1 := time.Date(2027, 1, 8, 10, 0, 0, 0, availJST)
	end1 := time.Date(2027, 1, 8, 11, 0, 0, 0, availJST)
	startOverlap := time.Date(2027, 1, 8, 10, 30, 0, 0, availJST)
	endOverlap := time.Date(2027, 1, 8, 11, 30, 0, 0, availJST)
	startAdjacent := time.Date(2027, 1, 8, 11, 0, 0, 0, availJST) // starts at exactly end1 (no overlap)
	endAdjacent := time.Date(2027, 1, 8, 12, 0, 0, 0, availJST)

	// First reservation succeeds
	insertBlockReservation(t, db, tenantAID, staffAID, start1, end1)

	t.Run("同じ担当者の重なりをDBが拒否する", func(t *testing.T) {
		_, err := db.Exec(`
			INSERT INTO reservations (tenant_id, staff_id, kind, source, status, start_at, end_at)
			VALUES ($1, $2, 'block', 'owner', 'confirmed', $3, $4)`,
			tenantAID, staffAID, startOverlap, endOverlap,
		)
		require.Error(t, err)
		var pgErr *pq.Error
		require.ErrorAs(t, err, &pgErr)
		assert.Equal(t, "23P01", string(pgErr.Code))
	})

	t.Run("別の担当者は重なっても登録できる", func(t *testing.T) {
		_, err := db.Exec(`
			INSERT INTO reservations (tenant_id, staff_id, kind, source, status, start_at, end_at)
			VALUES ($1, $2, 'block', 'owner', 'confirmed', $3, $4)`,
			tenantAID, staffBID, startOverlap, endOverlap,
		)
		require.NoError(t, err)
	})

	t.Run("別の店の担当者は重なっても登録できる", func(t *testing.T) {
		_, err := db.Exec(`
			INSERT INTO reservations (tenant_id, staff_id, kind, source, status, start_at, end_at)
			VALUES ($1, $2, 'block', 'owner', 'confirmed', $3, $4)`,
			tenantBID, staffCID, startOverlap, endOverlap,
		)
		require.NoError(t, err)
	})

	t.Run("取消済みとの重なりは登録できる", func(t *testing.T) {
		_, err := db.Exec(`
			INSERT INTO reservations (tenant_id, staff_id, kind, source, status, start_at, end_at, cancelled_at, cancelled_by)
			VALUES ($1, $2, 'block', 'owner', 'cancelled', $3, $4, now(), 'owner')`,
			tenantAID, staffAID, startOverlap, endOverlap,
		)
		require.NoError(t, err)
	})

	t.Run("ちょうど隣り合う時間は重ならない", func(t *testing.T) {
		// start at exactly end1 → half-open [start, end) → no overlap
		_, err := db.Exec(`
			INSERT INTO reservations (tenant_id, staff_id, kind, source, status, start_at, end_at)
			VALUES ($1, $2, 'block', 'owner', 'confirmed', $3, $4)`,
			tenantAID, staffAID, startAdjacent, endAdjacent,
		)
		require.NoError(t, err)
	})
}
