package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gitksusa/salon-reserve/backend/internal/handler"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

func keys(m map[string]json.RawMessage) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}

// TestPublicGetTenant_Full verifies a 200 response with the exact JSON structure specified.
func TestPublicGetTenant_Full(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := insertTenant(t, db, "test-salon", "テストサロン")

	_, err := db.Exec(
		`INSERT INTO tenant_site_settings (tenant_id, template_type, mood) VALUES ($1, 'trust', 'russet')`, tenantID,
	)
	require.NoError(t, err)

	_, err = db.Exec(
		`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID,
	)
	require.NoError(t, err)

	_, err = db.Exec(
		`INSERT INTO staff (tenant_id, name, profile, created_at) VALUES ($1, 'テスト 花子', 'プロフィール文', clock_timestamp())`,
		tenantID,
	)
	require.NoError(t, err)

	_, err = db.Exec(
		`INSERT INTO menus (tenant_id, name, description, price, duration_minutes, created_at)
		 VALUES ($1, 'ワンカラー', 'お好きな色で。', 5500, 60, clock_timestamp())`,
		tenantID,
	)
	require.NoError(t, err)

	publicRepo := repository.NewPublicRepository(db)
	publicH := handler.NewPublicHandler(publicRepo, time.Now)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/public/tenants/:slug", publicH.GetTenant)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/public/tenants/test-salon", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	// Decode strictly: unknown fields must not be present.
	dec := json.NewDecoder(bytes.NewReader(w.Body.Bytes()))
	dec.DisallowUnknownFields()

	var resp struct {
		Tenant struct {
			Slug        string  `json:"slug"`
			Name        string  `json:"name"`
			PhoneNumber *string `json:"phoneNumber"`
		} `json:"tenant"`
		Site struct {
			TemplateType string  `json:"templateType"`
			Mood         *string `json:"mood"`
		} `json:"site"`
		Booking struct {
			OpenTime                string `json:"openTime"`
			CloseTime               string `json:"closeTime"`
			ClosedWeekdays          []int  `json:"closedWeekdays"`
			IsStaffSelectionEnabled bool   `json:"isStaffSelectionEnabled"`
			MaxActiveReservations   int    `json:"maxActiveReservations"`
		} `json:"booking"`
		Staff []struct {
			ID      string  `json:"id"`
			Name    string  `json:"name"`
			Profile *string `json:"profile"`
		} `json:"staff"`
		Menus []struct {
			ID              string  `json:"id"`
			Name            string  `json:"name"`
			Description     *string `json:"description"`
			Price           int     `json:"price"`
			DurationMinutes int     `json:"durationMinutes"`
		} `json:"menus"`
	}
	require.NoError(t, dec.Decode(&resp))

	// Verify top-level keys are exactly the 5 expected.
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	assert.ElementsMatch(t, []string{"tenant", "site", "booking", "staff", "menus"}, keys(raw))

	assert.Equal(t, "test-salon", resp.Tenant.Slug)
	assert.Equal(t, "テストサロン", resp.Tenant.Name)
	assert.Nil(t, resp.Tenant.PhoneNumber)

	assert.Equal(t, "trust", resp.Site.TemplateType)
	require.NotNil(t, resp.Site.Mood)
	assert.Equal(t, "russet", *resp.Site.Mood)

	assert.Equal(t, "10:00", resp.Booking.OpenTime)
	assert.Equal(t, "19:00", resp.Booking.CloseTime)
	assert.Equal(t, []int{0}, resp.Booking.ClosedWeekdays)
	assert.False(t, resp.Booking.IsStaffSelectionEnabled) // only 1 active staff
	assert.Equal(t, 2, resp.Booking.MaxActiveReservations)

	require.Len(t, resp.Staff, 1)
	assert.Equal(t, "テスト 花子", resp.Staff[0].Name)
	require.NotNil(t, resp.Staff[0].Profile)
	assert.Equal(t, "プロフィール文", *resp.Staff[0].Profile)

	require.Len(t, resp.Menus, 1)
	assert.Equal(t, "ワンカラー", resp.Menus[0].Name)
	require.NotNil(t, resp.Menus[0].Description)
	assert.Equal(t, "お好きな色で。", *resp.Menus[0].Description)
	assert.Equal(t, 5500, resp.Menus[0].Price)
	assert.Equal(t, 60, resp.Menus[0].DurationMinutes)
}

// TestPublicGetTenant_CrossTenantIsolation verifies store A's response does not
// include store B's staff or menus when both stores have data.
func TestPublicGetTenant_CrossTenantIsolation(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantAID := insertTenant(t, db, "salon-a", "サロンA")
	tenantBID := insertTenant(t, db, "salon-b", "サロンB")

	for _, id := range []string{tenantAID, tenantBID} {
		_, err := db.Exec(`INSERT INTO tenant_site_settings (tenant_id, template_type) VALUES ($1, 'trust')`, id)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, id)
		require.NoError(t, err)
	}

	_, err := db.Exec(
		`INSERT INTO staff (tenant_id, name, created_at) VALUES ($1, 'スタッフA', clock_timestamp())`, tenantAID,
	)
	require.NoError(t, err)
	_, err = db.Exec(
		`INSERT INTO staff (tenant_id, name, created_at) VALUES ($1, 'スタッフB', clock_timestamp())`, tenantBID,
	)
	require.NoError(t, err)
	_, err = db.Exec(
		`INSERT INTO menus (tenant_id, name, price, duration_minutes, created_at) VALUES ($1, 'メニューA', 1000, 30, clock_timestamp())`, tenantAID,
	)
	require.NoError(t, err)
	_, err = db.Exec(
		`INSERT INTO menus (tenant_id, name, price, duration_minutes, created_at) VALUES ($1, 'メニューB', 2000, 60, clock_timestamp())`, tenantBID,
	)
	require.NoError(t, err)

	publicRepo := repository.NewPublicRepository(db)
	publicH := handler.NewPublicHandler(publicRepo, time.Now)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/public/tenants/:slug", publicH.GetTenant)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/tenants/salon-a", nil))
	require.Equal(t, http.StatusOK, w.Code)

	var respA struct {
		Staff []struct {
			Name string `json:"name"`
		} `json:"staff"`
		Menus []struct {
			Name string `json:"name"`
		} `json:"menus"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &respA))
	require.Len(t, respA.Staff, 1)
	assert.Equal(t, "スタッフA", respA.Staff[0].Name)
	require.Len(t, respA.Menus, 1)
	assert.Equal(t, "メニューA", respA.Menus[0].Name)
}

// TestPublicGetTenant_InactiveAndDeletedHidden verifies inactive/deleted staff and menus
// are excluded, and results are ordered by registration (created_at).
func TestPublicGetTenant_InactiveAndDeletedHidden(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := insertTenant(t, db, "order-salon", "順序サロン")
	_, err := db.Exec(`INSERT INTO tenant_site_settings (tenant_id, template_type) VALUES ($1, 'trust')`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO staff (tenant_id, name, created_at) VALUES ($1, '1番目', clock_timestamp())`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO staff (tenant_id, name, is_active, created_at) VALUES ($1, '停止中', false, clock_timestamp())`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO staff (tenant_id, name, deleted_at, created_at) VALUES ($1, '削除済み', now(), clock_timestamp())`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO staff (tenant_id, name, created_at) VALUES ($1, '2番目', clock_timestamp())`, tenantID)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO menus (tenant_id, name, price, duration_minutes, created_at) VALUES ($1, 'メニュー1', 1000, 30, clock_timestamp())`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO menus (tenant_id, name, price, duration_minutes, is_active, created_at) VALUES ($1, '停止メニュー', 2000, 60, false, clock_timestamp())`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO menus (tenant_id, name, price, duration_minutes, deleted_at, created_at) VALUES ($1, '削除メニュー', 3000, 90, now(), clock_timestamp())`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO menus (tenant_id, name, price, duration_minutes, created_at) VALUES ($1, 'メニュー2', 4000, 120, clock_timestamp())`, tenantID)
	require.NoError(t, err)

	publicRepo := repository.NewPublicRepository(db)
	publicH := handler.NewPublicHandler(publicRepo, time.Now)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/public/tenants/:slug", publicH.GetTenant)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/tenants/order-salon", nil))
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		Staff []struct {
			Name string `json:"name"`
		} `json:"staff"`
		Menus []struct {
			Name string `json:"name"`
		} `json:"menus"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	require.Len(t, resp.Staff, 2)
	assert.Equal(t, "1番目", resp.Staff[0].Name)
	assert.Equal(t, "2番目", resp.Staff[1].Name)

	require.Len(t, resp.Menus, 2)
	assert.Equal(t, "メニュー1", resp.Menus[0].Name)
	assert.Equal(t, "メニュー2", resp.Menus[1].Name)
}

// TestPublicGetTenant_404Cases verifies that missing store, deleted store,
// missing site_settings, and missing booking_settings all return the same 404 body.
func TestPublicGetTenant_404Cases(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	publicRepo := repository.NewPublicRepository(db)
	publicH := handler.NewPublicHandler(publicRepo, time.Now)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/public/tenants/:slug", publicH.GetTenant)

	check := func(slug string) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/tenants/"+slug, nil))
		assert.Equal(t, http.StatusNotFound, w.Code)
		return w.Body.String()
	}

	// 1. Store does not exist.
	body1 := check("no-such-salon")

	// 2. Store is deleted.
	deletedID := insertTenant(t, db, "deleted-salon", "削除済み")
	_, err := db.Exec(`UPDATE tenants SET deleted_at = now() WHERE id = $1`, deletedID)
	require.NoError(t, err)
	body2 := check("deleted-salon")

	// 3. Store exists but site_settings is missing.
	noSiteID := insertTenant(t, db, "no-site", "サイト設定なし")
	_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, noSiteID)
	require.NoError(t, err)
	body3 := check("no-site")

	// 4. Store exists but booking_settings is missing.
	noBookingID := insertTenant(t, db, "no-booking", "受付設定なし")
	_, err = db.Exec(`INSERT INTO tenant_site_settings (tenant_id, template_type) VALUES ($1, 'trust')`, noBookingID)
	require.NoError(t, err)
	body4 := check("no-booking")

	// All bodies must be identical.
	assert.Equal(t, body1, body2)
	assert.Equal(t, body1, body3)
	assert.Equal(t, body1, body4)
}

// TestPublicGetTenant_EmptyArrays verifies that zero staff/menus returns [] not null.
func TestPublicGetTenant_EmptyArrays(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := insertTenant(t, db, "empty-salon", "空サロン")
	_, err := db.Exec(`INSERT INTO tenant_site_settings (tenant_id, template_type) VALUES ($1, 'trust')`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID)
	require.NoError(t, err)

	publicRepo := repository.NewPublicRepository(db)
	publicH := handler.NewPublicHandler(publicRepo, time.Now)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/public/tenants/:slug", publicH.GetTenant)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/tenants/empty-salon", nil))
	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, `"staff":[]`)
	assert.Contains(t, body, `"menus":[]`)
}

// TestPublicGetTenant_IsStaffSelectionEnabled verifies the isStaffSelectionEnabled and
// maxActiveReservations fields in the booking section.
func TestPublicGetTenant_IsStaffSelectionEnabled(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)

	setup := func(slug, name string) string {
		t.Helper()
		tenantID := insertTenant(t, db, slug, name)
		_, err := db.Exec(`INSERT INTO tenant_site_settings (tenant_id, template_type) VALUES ($1, 'trust')`, tenantID)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID)
		require.NoError(t, err)
		return tenantID
	}
	addStaff := func(tenantID, name string, active bool) {
		t.Helper()
		_, err := db.Exec(
			`INSERT INTO staff (tenant_id, name, is_active, created_at) VALUES ($1, $2, $3, clock_timestamp())`,
			tenantID, name, active,
		)
		require.NoError(t, err)
	}
	getBooking := func(slug string) struct {
		IsStaffSelectionEnabled bool `json:"isStaffSelectionEnabled"`
		MaxActiveReservations   int  `json:"maxActiveReservations"`
	} {
		t.Helper()
		publicRepo := repository.NewPublicRepository(db)
		publicH := handler.NewPublicHandler(publicRepo, time.Now)
		gin.SetMode(gin.TestMode)
		r := gin.New()
		r.GET("/api/public/tenants/:slug", publicH.GetTenant)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/tenants/"+slug, nil))
		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Body.String(), `"isStaffSelectionEnabled":`)
		var resp struct {
			Booking struct {
				IsStaffSelectionEnabled bool `json:"isStaffSelectionEnabled"`
				MaxActiveReservations   int  `json:"maxActiveReservations"`
			} `json:"booking"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Booking
	}

	// setting on + 2 active staff → true
	tenantA := setup("sse-a", "テストA")
	addStaff(tenantA, "スタッフ1", true)
	addStaff(tenantA, "スタッフ2", true)
	bA := getBooking("sse-a")
	assert.True(t, bA.IsStaffSelectionEnabled)

	// setting on + 1 active staff → false
	tenantB := setup("sse-b", "テストB")
	addStaff(tenantB, "スタッフ1", true)
	bB := getBooking("sse-b")
	assert.False(t, bB.IsStaffSelectionEnabled)

	// setting on + 2 staff, 1 inactive → false
	tenantC := setup("sse-c", "テストC")
	addStaff(tenantC, "有効", true)
	addStaff(tenantC, "停止", false)
	bC := getBooking("sse-c")
	assert.False(t, bC.IsStaffSelectionEnabled)

	// setting off + 2 active staff → false
	tenantD := setup("sse-d", "テストD")
	addStaff(tenantD, "スタッフ1", true)
	addStaff(tenantD, "スタッフ2", true)
	_, err := db.Exec(`UPDATE tenant_booking_settings SET is_staff_selection_enabled = false WHERE tenant_id = $1`, tenantD)
	require.NoError(t, err)
	bD := getBooking("sse-d")
	assert.False(t, bD.IsStaffSelectionEnabled)

	// maxActiveReservations = setting value
	tenantE := setup("sse-e", "テストE")
	_, err = db.Exec(`UPDATE tenant_booking_settings SET max_active_reservations = 5 WHERE tenant_id = $1`, tenantE)
	require.NoError(t, err)
	bE := getBooking("sse-e")
	assert.Equal(t, 5, bE.MaxActiveReservations)
}
