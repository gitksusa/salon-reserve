package handler_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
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

func newMenuDB(t *testing.T) *sql.DB {
	t.Helper()
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })
	cleanSchema(t, db)
	applySchema(t, db)
	return db
}

// setupMenuTenant creates a tenant with booking_settings and site_settings.
func setupMenuTenant(t *testing.T, db *sql.DB, slug string) string {
	t.Helper()
	tenantID := insertTenant(t, db, slug, slug+"名")
	_, err := db.Exec(`INSERT INTO tenant_booking_settings (tenant_id) VALUES ($1)`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO tenant_site_settings (tenant_id, template_type) VALUES ($1, 'trust')`, tenantID)
	require.NoError(t, err)
	return tenantID
}

func insertMenuRow2(t *testing.T, db *sql.DB, tenantID, name string, price, duration int, active bool) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO menus (tenant_id, name, price, duration_minutes, is_active, created_at) VALUES ($1,$2,$3,$4,$5,clock_timestamp()) RETURNING id`,
		tenantID, name, price, duration, active,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

// newMenuOwner inserts an owner user, adds membership, and returns a JWT token.
func newMenuOwner(t *testing.T, db *sql.DB, tenantID, email string) string {
	t.Helper()
	ownerID := insertUser(t, db, "オーナー", email, true)
	insertMembership(t, db, tenantID, ownerID, "owner")
	return makeJWT(t, ownerID, testJWTKey)
}

func newMenuRouter(t *testing.T, db *sql.DB, nowFn func() time.Time) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	userRepo := repository.NewUserRepository(db)
	tenantRepo := repository.NewTenantRepository(db)
	menuRepo := repository.NewMenuRepository(db)
	publicRepo := repository.NewPublicRepository(db)

	requireAuth := middleware.RequireAuth(userRepo, testJWTKey)
	requireTenant := middleware.RequireTenant(tenantRepo)

	menuH := handler.NewMenuHandler(menuRepo)
	publicH := handler.NewPublicHandler(publicRepo, nowFn)

	r := gin.New()
	r.GET("/api/public/tenants/:slug", publicH.GetTenant)
	r.POST("/api/public/tenants/:slug/reservations", publicH.CreateReservation)

	admin := r.Group("/api/admin/tenants/:slug", requireAuth, requireTenant)
	admin.GET("/menus", menuH.ListMenus)
	admin.POST("/menus", menuH.CreateMenu)
	admin.PUT("/menus/:menuId", menuH.UpdateMenu)

	return r
}

func doMenuRequest(t *testing.T, r *gin.Engine, method, path, token string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	var req *http.Request
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		req = httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: token})
	}
	r.ServeHTTP(w, req)
	return w
}

// putMenu sends body as someone who has just opened the menu. Give "updatedAt"
// in body to send something else.
func putMenu(t *testing.T, db *sql.DB, r *gin.Engine, slug, menuID, token string, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	sent := map[string]interface{}{"updatedAt": menuUpdatedAt(t, db, menuID)}
	maps.Copy(sent, body)
	return doMenuRequest(t, r, "PUT", "/api/admin/tenants/"+slug+"/menus/"+menuID, token, sent)
}

func menuUpdatedAt(t *testing.T, db *sql.DB, menuID string) string {
	t.Helper()
	var at time.Time
	err := db.QueryRow(`SELECT updated_at FROM menus WHERE id::text = $1`, menuID).Scan(&at)
	if !errors.Is(err, sql.ErrNoRows) {
		require.NoError(t, err)
	}
	return at.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func menuBody(name string, desc *string, price, duration int, active bool) map[string]interface{} {
	body := map[string]interface{}{
		"name": name, "price": price, "durationMinutes": duration, "isActive": active,
	}
	if desc != nil {
		body["description"] = *desc
	}
	return body
}

// ---------- test 1: 一覧 ----------

func TestMenuList(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-list")
	token := newMenuOwner(t, db, tenantID, "owner-list@example.com")
	tenantBID := setupMenuTenant(t, db, "menu-list-b")
	r := newMenuRouter(t, db, time.Now)

	t.Run("0件は[]", func(t *testing.T) {
		w := doMenuRequest(t, r, "GET", "/api/admin/tenants/menu-list/menus", token, nil)
		require.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{"menus":[]}`, w.Body.String())
	})

	id1 := insertMenuRow2(t, db, tenantID, "メニュー1", 1000, 30, true)
	id2 := insertMenuRow2(t, db, tenantID, "停止メニュー", 2000, 60, false)
	insertMenuRow2(t, db, tenantBID, "他店メニュー", 3000, 90, true)
	delID := insertMenuRow2(t, db, tenantID, "削除メニュー", 4000, 120, true)
	_, err := db.Exec(`UPDATE menus SET deleted_at = now() WHERE id = $1`, delID)
	require.NoError(t, err)

	t.Run("停止中を含み削除済みと他店を含まない・順番どおり", func(t *testing.T) {
		w := doMenuRequest(t, r, "GET", "/api/admin/tenants/menu-list/menus", token, nil)
		require.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Menus []struct {
				ID       string  `json:"id"`
				Name     string  `json:"name"`
				IsActive bool    `json:"isActive"`
				Desc     *string `json:"description"`
				Price    int     `json:"price"`
				Duration int     `json:"durationMinutes"`
			} `json:"menus"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		require.Len(t, resp.Menus, 2)
		assert.Equal(t, id1, resp.Menus[0].ID)
		assert.Equal(t, id2, resp.Menus[1].ID)
		assert.True(t, resp.Menus[0].IsActive)
		assert.False(t, resp.Menus[1].IsActive)
	})

	_ = tenantBID
}

// ---------- test 2: 追加 ----------

func TestMenuCreate(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-create")
	token := newMenuOwner(t, db, tenantID, "owner-create@example.com")
	r := newMenuRouter(t, db, time.Now)

	t.Run("201・前後の空白を除いた値が保存される", func(t *testing.T) {
		body := map[string]interface{}{
			"name": "  ワンカラー  ", "description": "説明", "price": 5500, "durationMinutes": 60, "isActive": true,
		}
		w := doMenuRequest(t, r, "POST", "/api/admin/tenants/menu-create/menus", token, body)
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

		var resp struct {
			Menu struct {
				ID          string  `json:"id"`
				Name        string  `json:"name"`
				Description *string `json:"description"`
				Price       int     `json:"price"`
				Duration    int     `json:"durationMinutes"`
				IsActive    bool    `json:"isActive"`
			} `json:"menu"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "ワンカラー", resp.Menu.Name)
		require.NotNil(t, resp.Menu.Description)
		assert.Equal(t, "説明", *resp.Menu.Description)
		assert.Equal(t, 5500, resp.Menu.Price)
		assert.Equal(t, 60, resp.Menu.Duration)
		assert.True(t, resp.Menu.IsActive)
		assert.NotEmpty(t, resp.Menu.ID)

		// 一覧に出る
		w2 := doMenuRequest(t, r, "GET", "/api/admin/tenants/menu-create/menus", token, nil)
		require.Equal(t, http.StatusOK, w2.Code)
		assert.Contains(t, w2.Body.String(), "ワンカラー")
	})

	t.Run("descriptionの空文字はnullで保存される", func(t *testing.T) {
		body := map[string]interface{}{
			"name": "テスト2", "description": "", "price": 1000, "durationMinutes": 30, "isActive": false,
		}
		w := doMenuRequest(t, r, "POST", "/api/admin/tenants/menu-create/menus", token, body)
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

		var resp struct {
			Menu struct {
				Description *string `json:"description"`
			} `json:"menu"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Nil(t, resp.Menu.Description)
	})
}

// ---------- test 3: 更新 ----------

func TestMenuUpdate(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-update")
	token := newMenuOwner(t, db, tenantID, "owner-update@example.com")
	menuID := insertMenuRow2(t, db, tenantID, "元の名前", 1000, 30, true)
	otherID := insertMenuRow2(t, db, tenantID, "別のメニュー", 2000, 60, true)
	r := newMenuRouter(t, db, time.Now)

	var before time.Time
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM menus WHERE id = $1`, menuID).Scan(&before))

	time.Sleep(5 * time.Millisecond)

	newDesc := "新しい説明"
	body := map[string]interface{}{
		"name": "新しい名前", "description": newDesc, "price": 5500, "durationMinutes": 60, "isActive": false,
	}
	w := putMenu(t, db, r, "menu-update", menuID, token, body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var resp struct {
		Menu struct {
			ID          string  `json:"id"`
			Name        string  `json:"name"`
			Description *string `json:"description"`
			Price       int     `json:"price"`
			Duration    int     `json:"durationMinutes"`
			IsActive    bool    `json:"isActive"`
		} `json:"menu"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, menuID, resp.Menu.ID)
	assert.Equal(t, "新しい名前", resp.Menu.Name)
	require.NotNil(t, resp.Menu.Description)
	assert.Equal(t, newDesc, *resp.Menu.Description)
	assert.Equal(t, 5500, resp.Menu.Price)
	assert.Equal(t, 60, resp.Menu.Duration)
	assert.False(t, resp.Menu.IsActive)

	var after time.Time
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM menus WHERE id = $1`, menuID).Scan(&after))
	assert.True(t, after.After(before), "updated_at should advance")

	var otherPrice int
	require.NoError(t, db.QueryRow(`SELECT price FROM menus WHERE id = $1`, otherID).Scan(&otherPrice))
	assert.Equal(t, 2000, otherPrice)
}

// Someone else saved after the menu was opened: nothing may be overwritten.
func TestMenuChangedByOthers(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-others")
	token := newMenuOwner(t, db, tenantID, "owner-others@example.com")
	menuID := insertMenuRow2(t, db, tenantID, "ワンカラー", 5500, 60, true)
	r := newMenuRouter(t, db, time.Now)
	put := func(updatedAt any, body map[string]interface{}) *httptest.ResponseRecorder {
		body["updatedAt"] = updatedAt
		return putMenu(t, db, r, "menu-others", menuID, token, body)
	}
	decode := func(w *httptest.ResponseRecorder) model.AdminMenu {
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var resp struct{ Menu model.AdminMenu }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Menu
	}

	var list struct{ Menus []model.AdminMenu }
	w := doMenuRequest(t, r, "GET", "/api/admin/tenants/menu-others/menus", token, nil)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	opened := list.Menus[0].UpdatedAt

	stopped := decode(put(opened, menuBody("ワンカラー", nil, 5500, 60, false)))
	assert.NotEqual(t, opened, stopped.UpdatedAt)

	desc := "説明だけ直した"
	w = put(opened, menuBody("ワンカラー", &desc, 5500, 60, true))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t, `{"error":"version conflict"}`, w.Body.String())
	w = doMenuRequest(t, r, "GET", "/api/admin/tenants/menu-others/menus", token, nil)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	assert.Equal(t, []model.AdminMenu{stopped}, list.Menus)

	// The answer to a save is enough to save again
	decode(put(stopped.UpdatedAt, menuBody("ワンカラー", &desc, 5500, 60, true)))

	for _, wrong := range []any{nil, 1} {
		w = put(wrong, menuBody("ワンカラー", nil, 5500, 60, true))
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.JSONEq(t, `{"error":"invalid request","fields":["updatedAt"]}`, w.Body.String())
	}
}

// ---------- test 4: 停止と再開 ----------

func TestMenuActivation(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-activation")
	token := newMenuOwner(t, db, tenantID, "owner-activation@example.com")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow2(t, db, tenantID, "ワンカラー", 5500, 60, true)
	r := newMenuRouter(t, db, fixedResvNow)

	checkPublic := func(wantIn bool) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/public/tenants/menu-activation", nil)
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Menus []struct {
				ID string `json:"id"`
			} `json:"menus"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		found := false
		for _, m := range resp.Menus {
			if m.ID == menuID {
				found = true
			}
		}
		assert.Equal(t, wantIn, found, "menu in public API: want %v", wantIn)
	}

	tryReserve := func(idemKey string) *httptest.ResponseRecorder {
		body := map[string]interface{}{
			"menuIds": []string{menuID}, "date": "2027-01-08", "time": "10:00",
			"totalMinutes": 60, "totalPrice": 5500,
			"lastNameKana": "テスト", "firstNameKana": "タロウ",
			"phone": "09000000000", "email": "test@example.com",
			"contactMethod": "email", "visitType": "first", "requestNote": "",
			"idempotencyKey": idemKey,
		}
		b, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/public/tenants/menu-activation/reservations", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}

	// 1. Active → public API に出る
	checkPublic(true)

	// 2. 停止
	w := putMenu(t, db, r, "menu-activation", menuID, token,
		menuBody("ワンカラー", nil, 5500, 60, false))
	require.Equal(t, http.StatusOK, w.Code)

	// 3. public API から消える
	checkPublic(false)

	// 4. 予約の確定は409 menu changed
	w2 := tryReserve("aa000000-0000-0000-0000-000000000001")
	assert.Equal(t, http.StatusConflict, w2.Code)
	assert.Contains(t, w2.Body.String(), "menu changed")

	// 5. 再開
	w = putMenu(t, db, r, "menu-activation", menuID, token,
		menuBody("ワンカラー", nil, 5500, 60, true))
	require.Equal(t, http.StatusOK, w.Code)

	// 6. public API に戻り、予約できる
	checkPublic(true)
	w2 = tryReserve("aa000000-0000-0000-0000-000000000002")
	assert.Equal(t, http.StatusCreated, w2.Code, w2.Body.String())
}

// ---------- test 5: 料金を変えても reservation_items は変わらない ----------

func TestMenuPriceChange(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-price")
	token := newMenuOwner(t, db, tenantID, "owner-price@example.com")
	insertActiveStaff(t, db, tenantID, "スタッフ1")
	menuID := insertMenuRow2(t, db, tenantID, "ワンカラー", 5500, 60, true)
	r := newMenuRouter(t, db, fixedResvNow)

	// 予約を作る
	body := map[string]interface{}{
		"menuIds": []string{menuID}, "date": "2027-01-08", "time": "10:00",
		"totalMinutes": 60, "totalPrice": 5500,
		"lastNameKana": "テスト", "firstNameKana": "タロウ",
		"phone": "09000000000", "email": "test@example.com",
		"contactMethod": "email", "visitType": "first", "requestNote": "",
		"idempotencyKey": "bb000000-0000-0000-0000-000000000001",
	}
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/public/tenants/menu-price/reservations", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	// 料金と名前を変える
	w2 := putMenu(t, db, r, "menu-price", menuID, token,
		menuBody("新しい名前", nil, 9999, 60, true))
	require.Equal(t, http.StatusOK, w2.Code)

	// reservation_items は元のまま
	var itemName string
	var itemPrice, itemDuration int
	require.NoError(t, db.QueryRow(
		`SELECT menu_name, price, duration_minutes FROM reservation_items WHERE tenant_id = $1`,
		tenantID,
	).Scan(&itemName, &itemPrice, &itemDuration))
	assert.Equal(t, "ワンカラー", itemName)
	assert.Equal(t, 5500, itemPrice)
	assert.Equal(t, 60, itemDuration)
}

// ---------- test 6: 検査 ----------

func TestMenuValidation(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-valid")
	token := newMenuOwner(t, db, tenantID, "owner-valid@example.com")
	r := newMenuRouter(t, db, time.Now)

	post := func(body map[string]interface{}) *httptest.ResponseRecorder {
		return doMenuRequest(t, r, "POST", "/api/admin/tenants/menu-valid/menus", token, body)
	}

	valid := func() map[string]interface{} {
		return map[string]interface{}{
			"name": "テスト", "price": 1000, "durationMinutes": 30, "isActive": true,
		}
	}

	fieldsOf := func(w *httptest.ResponseRecorder) []string {
		t.Helper()
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		var resp struct {
			Fields []string `json:"fields"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Fields
	}

	cases := []struct {
		name       string
		body       map[string]interface{}
		wantFields []string // nil = 成功
	}{
		// name
		{"name:50文字は通る", func() map[string]interface{} { b := valid(); b["name"] = strings.Repeat("あ", 50); return b }(), nil},
		{"name:51文字は誤り", func() map[string]interface{} { b := valid(); b["name"] = strings.Repeat("あ", 51); return b }(), []string{"name"}},
		{"name:空は誤り", func() map[string]interface{} { b := valid(); b["name"] = ""; return b }(), []string{"name"}},
		{"name:制御文字は誤り", func() map[string]interface{} { b := valid(); b["name"] = "テスト\x00名前"; return b }(), []string{"name"}},
		{"name:省くと誤り", func() map[string]interface{} { b := valid(); delete(b, "name"); return b }(), []string{"name"}},
		{"name:nullは誤り", func() map[string]interface{} { b := valid(); b["name"] = nil; return b }(), []string{"name"}},
		// description
		{"description:200文字は通る", func() map[string]interface{} { b := valid(); b["description"] = strings.Repeat("あ", 200); return b }(), nil},
		{"description:201文字は誤り", func() map[string]interface{} { b := valid(); b["description"] = strings.Repeat("あ", 201); return b }(), []string{"description"}},
		{"description:省いても通る", func() map[string]interface{} { b := valid(); delete(b, "description"); return b }(), nil},
		{"description:nullでも通る", func() map[string]interface{} { b := valid(); b["description"] = nil; return b }(), nil},
		{"description:空文字も通る", func() map[string]interface{} { b := valid(); b["description"] = ""; return b }(), nil},
		{"description:改行は可", func() map[string]interface{} { b := valid(); b["description"] = "1行目\n2行目"; return b }(), nil},
		{"description:タブは誤り", func() map[string]interface{} { b := valid(); b["description"] = "1行目\t続き"; return b }(), []string{"description"}},
		// price
		{"price:0は通る", func() map[string]interface{} { b := valid(); b["price"] = 0; return b }(), nil},
		{"price:1000000は通る", func() map[string]interface{} { b := valid(); b["price"] = 1_000_000; return b }(), nil},
		{"price:-1は誤り", func() map[string]interface{} { b := valid(); b["price"] = -1; return b }(), []string{"price"}},
		{"price:1000001は誤り", func() map[string]interface{} { b := valid(); b["price"] = 1_000_001; return b }(), []string{"price"}},
		{"price:5.5は誤り", func() map[string]interface{} { b := valid(); b["price"] = 5.5; return b }(), []string{"price"}},
		{"price:文字列は誤り", func() map[string]interface{} { b := valid(); b["price"] = "1000"; return b }(), []string{"price"}},
		{"price:省くと誤り", func() map[string]interface{} { b := valid(); delete(b, "price"); return b }(), []string{"price"}},
		{"price:nullは誤り", func() map[string]interface{} { b := valid(); b["price"] = nil; return b }(), []string{"price"}},
		// durationMinutes
		{"duration:5は通る", func() map[string]interface{} { b := valid(); b["durationMinutes"] = 5; return b }(), nil},
		{"duration:600は通る", func() map[string]interface{} { b := valid(); b["durationMinutes"] = 600; return b }(), nil},
		{"duration:4は誤り", func() map[string]interface{} { b := valid(); b["durationMinutes"] = 4; return b }(), []string{"durationMinutes"}},
		{"duration:601は誤り", func() map[string]interface{} { b := valid(); b["durationMinutes"] = 601; return b }(), []string{"durationMinutes"}},
		{"duration:7は誤り（5の倍数でない）", func() map[string]interface{} { b := valid(); b["durationMinutes"] = 7; return b }(), []string{"durationMinutes"}},
		{"duration:5.5は誤り", func() map[string]interface{} { b := valid(); b["durationMinutes"] = 5.5; return b }(), []string{"durationMinutes"}},
		{"duration:文字列\"60\"は誤り", func() map[string]interface{} { b := valid(); b["durationMinutes"] = "60"; return b }(), []string{"durationMinutes"}},
		{"duration:省くと誤り", func() map[string]interface{} { b := valid(); delete(b, "durationMinutes"); return b }(), []string{"durationMinutes"}},
		{"duration:nullは誤り", func() map[string]interface{} { b := valid(); b["durationMinutes"] = nil; return b }(), []string{"durationMinutes"}},
		// isActive
		{"isActive:省くと誤り", func() map[string]interface{} { b := valid(); delete(b, "isActive"); return b }(), []string{"isActive"}},
		{"isActive:nullは誤り", func() map[string]interface{} { b := valid(); b["isActive"] = nil; return b }(), []string{"isActive"}},
		{"isActive:文字列は誤り", func() map[string]interface{} { b := valid(); b["isActive"] = "true"; return b }(), []string{"isActive"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := post(tc.body)
			if tc.wantFields == nil {
				assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
			} else {
				assert.Equal(t, tc.wantFields, fieldsOf(w))
			}
		})
	}
}

// ---------- test 7: 本文全体の誤り ----------

func TestMenuBodyErrors(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-body-err")
	token := newMenuOwner(t, db, tenantID, "owner-bodyerr@example.com")
	r := newMenuRouter(t, db, time.Now)

	good := `{"name":"テスト","price":1000,"durationMinutes":30,"isActive":true}`

	doRaw := func(contentType, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/admin/tenants/menu-body-err/menus", strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: token})
		r.ServeHTTP(w, req)
		return w
	}

	cases := []struct{ name, ct, body string }{
		{"Content-Typeが違う", "text/plain", good},
		{"後ろに余分なJSON", "application/json", good + "{}"},
		{"知らない項目（tenantId）", "application/json", `{"tenantId":"x",` + good[1:]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doRaw(tc.ct, tc.body)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.JSONEq(t, `{"error":"invalid request","fields":[]}`, w.Body.String())
		})
	}
}

// ---------- test 8: 他店 / 削除済み / ない / UUID でない ----------

func TestMenuCrossTenant(t *testing.T) {
	db := newMenuDB(t)
	tenantAID := setupMenuTenant(t, db, "menu-cross-a")
	tenantBID := setupMenuTenant(t, db, "menu-cross-b")

	ownerAID := insertUser(t, db, "オーナーA", "owner-cross-a@example.com", true)
	ownerBID := insertUser(t, db, "オーナーB", "owner-cross-b@example.com", true)
	insertMembership(t, db, tenantAID, ownerAID, "owner")
	insertMembership(t, db, tenantBID, ownerBID, "owner")
	tokenA := makeJWT(t, ownerAID, testJWTKey)

	menuBID := insertMenuRow2(t, db, tenantBID, "店舗Bのメニュー", 1000, 30, true)
	r := newMenuRouter(t, db, time.Now)

	t.Run("他店のメニューIDをPUTすると404", func(t *testing.T) {
		w := putMenu(t, db, r, "menu-cross-a", menuBID, tokenA,
			menuBody("名前", nil, 1000, 30, true))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("他店のメニューは変わらない", func(t *testing.T) {
		var price int
		require.NoError(t, db.QueryRow(`SELECT price FROM menus WHERE id = $1`, menuBID).Scan(&price))
		assert.Equal(t, 1000, price)
	})

	t.Run("削除済みは404", func(t *testing.T) {
		delID := insertMenuRow2(t, db, tenantAID, "削除メニュー", 1000, 30, true)
		_, err := db.Exec(`UPDATE menus SET deleted_at = now() WHERE id = $1`, delID)
		require.NoError(t, err)
		w := putMenu(t, db, r, "menu-cross-a", delID, tokenA,
			menuBody("名前", nil, 1000, 30, true))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("存在しないIDは404", func(t *testing.T) {
		w := putMenu(t, db, r, "menu-cross-a", "00000000-0000-0000-0000-000000000000", tokenA,
			menuBody("名前", nil, 1000, 30, true))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("UUIDでない値は404", func(t *testing.T) {
		w := putMenu(t, db, r, "menu-cross-a", "not-a-uuid", tokenA,
			menuBody("名前", nil, 1000, 30, true))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

// ---------- test 9: 認証 ----------

func TestMenuAuth(t *testing.T) {
	db := newMenuDB(t)
	tenantAID := setupMenuTenant(t, db, "menu-auth-a")
	tenantBID := setupMenuTenant(t, db, "menu-auth-b")

	ownerAID := insertUser(t, db, "オーナーA", "owner-auth-a@example.com", true)
	ownerBID := insertUser(t, db, "オーナーB", "owner-auth-b@example.com", true)
	insertMembership(t, db, tenantAID, ownerAID, "owner")
	insertMembership(t, db, tenantBID, ownerBID, "owner")
	tokenA := makeJWT(t, ownerAID, testJWTKey)

	menuAID := insertMenuRow2(t, db, tenantAID, "メニューA", 1000, 30, true)
	r := newMenuRouter(t, db, time.Now)

	type spec struct{ method, pathA, pathB string }
	specs := []spec{
		{"GET", "/api/admin/tenants/menu-auth-a/menus", "/api/admin/tenants/menu-auth-b/menus"},
		{"POST", "/api/admin/tenants/menu-auth-a/menus", "/api/admin/tenants/menu-auth-b/menus"},
		{"PUT", "/api/admin/tenants/menu-auth-a/menus/" + menuAID, "/api/admin/tenants/menu-auth-b/menus/" + menuAID},
	}

	for _, sp := range specs {
		sp := sp
		t.Run("未ログインは401 "+sp.method, func(t *testing.T) {
			w := doMenuRequest(t, r, sp.method, sp.pathA, "", menuBody("名前", nil, 1000, 30, true))
			assert.Equal(t, http.StatusUnauthorized, w.Code)
		})
		t.Run("所属していない店舗は404 "+sp.method, func(t *testing.T) {
			w := doMenuRequest(t, r, sp.method, sp.pathB, tokenA, menuBody("名前", nil, 1000, 30, true))
			assert.Equal(t, http.StatusNotFound, w.Code)
		})
	}

	_ = tenantBID
}

// ---------- test 10: 上限 ----------

func TestMenuTooMany(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-too-many")
	token := newMenuOwner(t, db, tenantID, "owner-toomany@example.com")
	r := newMenuRouter(t, db, time.Now)

	t.Run("100件あると追加は409", func(t *testing.T) {
		for i := 0; i < 100; i++ {
			insertMenuRow2(t, db, tenantID, fmt.Sprintf("メニュー%d", i), 1000, 30, i%2 == 0)
		}
		w := doMenuRequest(t, r, "POST", "/api/admin/tenants/menu-too-many/menus", token,
			menuBody("超過メニュー", nil, 1000, 30, true))
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.JSONEq(t, `{"error":"too many menus"}`, w.Body.String())

		var count int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM menus WHERE tenant_id = $1`, tenantID).Scan(&count))
		assert.Equal(t, 100, count)
	})

	t.Run("99件に同時5件→201が1件、409が4件", func(t *testing.T) {
		_, err := db.Exec(`DELETE FROM menus WHERE tenant_id = $1`, tenantID)
		require.NoError(t, err)
		for i := 0; i < 99; i++ {
			insertMenuRow2(t, db, tenantID, fmt.Sprintf("既存%d", i), 1000, 30, true)
		}

		const n = 5
		var wg sync.WaitGroup
		results := make([]*httptest.ResponseRecorder, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i] = doMenuRequest(t, r, "POST", "/api/admin/tenants/menu-too-many/menus", token,
					menuBody(fmt.Sprintf("追加%d", i), nil, 1000, 30, true))
			}(i)
		}
		wg.Wait()

		assert.Equal(t, map[string]int{"201": 1, "409 too many menus": 4}, countResults(results))

		var count int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM menus WHERE tenant_id = $1`, tenantID).Scan(&count))
		assert.Equal(t, 100, count)
	})
}

// ---------- test 11: ロック待ち→503 ----------

func TestMenuLockTimeout(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-lock")
	token := newMenuOwner(t, db, tenantID, "owner-lock@example.com")
	menuID := insertMenuRow2(t, db, tenantID, "メニュー", 1000, 30, true)
	r := newMenuRouter(t, db, time.Now)

	lockTx, err := db.Begin()
	require.NoError(t, err)
	defer lockTx.Rollback() //nolint
	_, err = lockTx.Exec(`SELECT 1 FROM tenant_booking_settings WHERE tenant_id = $1 FOR UPDATE`, tenantID)
	require.NoError(t, err)

	w := putMenu(t, db, r, "menu-lock", menuID, token,
		menuBody("新名前", nil, 2000, 60, true))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.JSONEq(t, `{"error":"busy"}`, w.Body.String())

	var price int
	require.NoError(t, db.QueryRow(`SELECT price FROM menus WHERE id = $1`, menuID).Scan(&price))
	assert.Equal(t, 1000, price)
}

// ---------- test 11の続き: ロックが外れたら更新される／処理の途中の期限切れ ----------

func TestMenuUpdateWaitsForLock(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-wait")
	token := newMenuOwner(t, db, tenantID, "owner-wait@example.com")
	menuID := insertMenuRow2(t, db, tenantID, "メニュー", 1000, 30, true)
	r := newMenuRouter(t, db, time.Now)

	lockTx, err := db.Begin()
	require.NoError(t, err)
	defer lockTx.Rollback() //nolint
	_, err = lockTx.Exec(`SELECT 1 FROM tenant_booking_settings WHERE tenant_id = $1 FOR UPDATE`, tenantID)
	require.NoError(t, err)

	done := make(chan *httptest.ResponseRecorder)
	go func() {
		done <- putMenu(t, db, r, "menu-wait", menuID, token,
			menuBody("新名前", nil, 2000, 60, true))
	}()
	waitForLock(t, db, "FROM tenant_booking_settings")
	require.NoError(t, lockTx.Commit())
	assert.Equal(t, http.StatusOK, (<-done).Code)
}

func TestMenuDeadlineDuringUpdate(t *testing.T) {
	db := newMenuDB(t)
	tenantID := setupMenuTenant(t, db, "menu-deadline")
	menuID := insertMenuRow2(t, db, tenantID, "メニュー", 1000, 30, true)

	// Hold the menu itself, so the time runs out after the tenant lock was taken
	lockTx, err := db.Begin()
	require.NoError(t, err)
	defer lockTx.Rollback() //nolint
	_, err = lockTx.Exec(`SELECT 1 FROM menus WHERE id = $1 FOR UPDATE`, menuID)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err = repository.NewMenuRepository(db).UpdateMenu(ctx, tenantID, menuID,
		model.MenuInput{UpdatedAt: menuUpdatedAt(t, db, menuID), Name: "新名前", Price: 2000, DurationMinutes: 60, IsActive: true})
	assert.ErrorIs(t, err, repository.ErrBusy)
}
