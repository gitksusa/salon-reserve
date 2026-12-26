package handler_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/gitksusa/salon-reserve/backend/internal/handler"
	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

// openTestDB opens the test database. Fails if TEST_DATABASE_URL is not set
// or the database name does not end with "_test".
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err, "sql.Open")
	require.NoError(t, db.Ping(), "db.Ping")

	var dbName string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&dbName), "get db name")
	if !strings.HasSuffix(dbName, "_test") {
		db.Close()
		t.Fatalf("refusing to modify database %q: name must end with \"_test\"", dbName)
	}

	return db
}

// applySchema runs the three migration SQL files against the test database.
func applySchema(t *testing.T, db *sql.DB) {
	t.Helper()
	files := []string{
		"../../db/migrations/000001_create_tenants.up.sql",
		"../../db/migrations/000002_create_users.up.sql",
		"../../db/migrations/000003_create_tenant_users.up.sql",
	}
	for _, f := range files {
		content, err := os.ReadFile(f)
		require.NoError(t, err, "read %s", f)
		_, err = db.Exec(string(content))
		require.NoError(t, err, "exec %s", f)
	}
}

// cleanSchema drops the tables in reverse dependency order.
func cleanSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(`
		DROP TABLE IF EXISTS tenant_users;
		DROP TABLE IF EXISTS users;
		DROP TABLE IF EXISTS tenants;
	`)
	require.NoError(t, err, "clean schema")
}

// insertTenant inserts a tenant and returns its id.
func insertTenant(t *testing.T, db *sql.DB, slug, name string) string {
	t.Helper()
	var id string
	err := db.QueryRow(
		`INSERT INTO tenants (slug, name) VALUES ($1, $2) RETURNING id`,
		slug, name,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

// insertUser inserts a user (password is always "test-password") and returns its id.
func insertUser(t *testing.T, db *sql.DB, name, email string, enabled bool) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	require.NoError(t, err)
	var id string
	err = db.QueryRow(
		`INSERT INTO users (name, email, password, enabled) VALUES ($1, $2, $3, $4) RETURNING id`,
		name, email, string(hash), enabled,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

// insertMembership creates a tenant_users row.
func insertMembership(t *testing.T, db *sql.DB, tenantID, userID, role string) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO tenant_users (tenant_id, user_id, role) VALUES ($1, $2, $3)`,
		tenantID, userID, role,
	)
	require.NoError(t, err)
}

func makeJWT(t *testing.T, userID string, key []byte) string {
	t.Helper()
	claims := &middleware.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	str, err := tok.SignedString(key)
	require.NoError(t, err)
	return str
}

func newIntegrationRouter(db *sql.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	userRepo := repository.NewUserRepository(db)
	tenantRepo := repository.NewTenantRepository(db)
	authH := handler.NewAuthHandler(userRepo, tenantRepo, testJWTKey, "", false)
	tenantH := handler.NewTenantHandler()

	r := gin.New()
	requireAuth := middleware.RequireAuth(userRepo, testJWTKey)
	r.POST("/api/auth/login", authH.Login)
	r.GET("/api/admin/tenants/:slug",
		requireAuth,
		middleware.RequireTenant(tenantRepo),
		tenantH.Dashboard,
	)
	r.GET("/api/auth/me", requireAuth, authH.Me)
	return r
}

func doGet(t *testing.T, r *gin.Engine, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: token})
	}
	r.ServeHTTP(w, req)
	return w
}

// test 3: tenant access control using real PostgreSQL
func TestTenantAccess(t *testing.T) {
	db := openTestDB(t)
	// LIFO: cleanSchema runs first, db.Close runs second
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })

	cleanSchema(t, db)
	applySchema(t, db)

	tenantAID := insertTenant(t, db, "salon-a", "サロンA")
	tenantBID := insertTenant(t, db, "salon-b", "サロンB")

	ownerAID := insertUser(t, db, "オーナーA", "owner-a@example.com", true)
	ownerBID := insertUser(t, db, "オーナーB", "owner-b@example.com", true)

	insertMembership(t, db, tenantAID, ownerAID, "owner")
	insertMembership(t, db, tenantBID, ownerBID, "owner")

	r := newIntegrationRouter(db)

	tokenA := makeJWT(t, ownerAID, testJWTKey)
	tokenB := makeJWT(t, ownerBID, testJWTKey)

	t.Run("owner A can access salon-a", func(t *testing.T) {
		w := doGet(t, r, "/api/admin/tenants/salon-a", tokenA)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("owner B can access salon-b", func(t *testing.T) {
		w := doGet(t, r, "/api/admin/tenants/salon-b", tokenB)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("owner A gets 404 for salon-b", func(t *testing.T) {
		w := doGet(t, r, "/api/admin/tenants/salon-b", tokenA)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("owner B gets 404 for salon-a", func(t *testing.T) {
		w := doGet(t, r, "/api/admin/tenants/salon-a", tokenB)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("non-existent tenant slug returns same 404", func(t *testing.T) {
		w := doGet(t, r, "/api/admin/tenants/does-not-exist", tokenA)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("deleted tenant returns 404", func(t *testing.T) {
		deletedID := insertTenant(t, db, "salon-deleted", "削除済みサロン")
		insertMembership(t, db, deletedID, ownerAID, "owner")
		_, err := db.Exec(`UPDATE tenants SET deleted_at = now() WHERE id = $1`, deletedID)
		require.NoError(t, err)

		w := doGet(t, r, "/api/admin/tenants/salon-deleted", tokenA)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("deleted membership returns 404", func(t *testing.T) {
		tenantCID := insertTenant(t, db, "salon-c", "サロンC")
		insertMembership(t, db, tenantCID, ownerAID, "owner")
		_, err := db.Exec(
			`UPDATE tenant_users SET deleted_at = now() WHERE tenant_id = $1 AND user_id = $2`,
			tenantCID, ownerAID,
		)
		require.NoError(t, err)

		w := doGet(t, r, "/api/admin/tenants/salon-c", tokenA)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("staff role returns 404", func(t *testing.T) {
		tenantDID := insertTenant(t, db, "salon-d", "サロンD")
		staffID := insertUser(t, db, "スタッフ", "staff@example.com", true)
		insertMembership(t, db, tenantDID, staffID, "staff")

		tokenStaff := makeJWT(t, staffID, testJWTKey)
		w := doGet(t, r, "/api/admin/tenants/salon-d", tokenStaff)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

// test 4: disabled user is rejected even with a valid JWT
func TestDisabledUser(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })

	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := insertTenant(t, db, "salon-x", "サロンX")
	disabledID := insertUser(t, db, "停止ユーザー", "disabled@example.com", false)
	insertMembership(t, db, tenantID, disabledID, "owner")

	r := newIntegrationRouter(db)
	token := makeJWT(t, disabledID, testJWTKey)

	t.Run("disabled user is rejected on /me", func(t *testing.T) {
		w := doGet(t, r, "/api/auth/me", token)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("disabled user is rejected on tenant dashboard", func(t *testing.T) {
		w := doGet(t, r, "/api/admin/tenants/salon-x", token)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("user disabled after login is rejected on next request", func(t *testing.T) {
		activeID := insertUser(t, db, "後で停止", "will-disable@example.com", true)
		tokenActive := makeJWT(t, activeID, testJWTKey)

		// first request succeeds
		w := doGet(t, r, "/api/auth/me", tokenActive)
		assert.Equal(t, http.StatusOK, w.Code)

		// user is disabled between requests
		_, err := db.Exec(`UPDATE users SET enabled = false WHERE id = $1`, activeID)
		require.NoError(t, err)

		// next request is rejected
		w = doGet(t, r, "/api/auth/me", tokenActive)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
}

// test 13: full flow — login → /me → open tenant slug
func TestFullLoginFlow(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })

	cleanSchema(t, db)
	applySchema(t, db)

	tenantID := insertTenant(t, db, "salon-flow", "フローテスト店")
	userID := insertUser(t, db, "フローオーナー", "flow@example.com", true)
	insertMembership(t, db, tenantID, userID, "owner")

	r := newIntegrationRouter(db)

	// 1. Login with correct credentials
	loginBody := bytes.NewBufferString(`{"email":"flow@example.com","password":"test-password"}`)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", loginBody)
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "login should succeed")

	// Extract session cookie
	var sessionCookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == middleware.CookieName {
			sessionCookie = c
			break
		}
	}
	require.NotNil(t, sessionCookie, "session cookie must be set after login")

	// 2. GET /api/auth/me and extract tenants[0].slug
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(sessionCookie)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "/me should succeed")

	var meResp struct {
		Tenants []struct {
			Slug string `json:"slug"`
		} `json:"tenants"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &meResp), "parse /me response")
	require.Len(t, meResp.Tenants, 1, "should have exactly one tenant")
	slug := meResp.Tenants[0].Slug
	assert.Equal(t, "salon-flow", slug)

	// 3. Open tenant dashboard using the slug from /me
	w = doGet(t, r, "/api/admin/tenants/"+slug, sessionCookie.Value)
	assert.Equal(t, http.StatusOK, w.Code, "tenant dashboard should return 200")
}

// test 14: wrong password, unknown email, disabled user all return same status and body
func TestLoginRejectsWithSameResponse(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { db.Close() })
	t.Cleanup(func() { cleanSchema(t, db) })

	cleanSchema(t, db)
	applySchema(t, db)

	insertUser(t, db, "有効ユーザー", "enabled@example.com", true)
	insertUser(t, db, "停止ユーザー", "disabled@example.com", false)

	r := newIntegrationRouter(db)

	doLogin := func(email, password string) *httptest.ResponseRecorder {
		body := bytes.NewBufferString(
			fmt.Sprintf(`{"email":%q,"password":%q}`, email, password),
		)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}

	wrongPass := doLogin("enabled@example.com", "wrong-password")
	unknownEmail := doLogin("nobody@example.com", "any-password")
	disabledUser := doLogin("disabled@example.com", "test-password") // correct password, disabled account

	// All must return 401
	assert.Equal(t, http.StatusUnauthorized, wrongPass.Code, "wrong password")
	assert.Equal(t, http.StatusUnauthorized, unknownEmail.Code, "unknown email")
	assert.Equal(t, http.StatusUnauthorized, disabledUser.Code, "disabled user")

	// All must have identical response bodies
	assert.Equal(t, wrongPass.Body.String(), unknownEmail.Body.String(), "wrong pass vs unknown email body must match")
	assert.Equal(t, wrongPass.Body.String(), disabledUser.Body.String(), "wrong pass vs disabled user body must match")
}

func TestMain(m *testing.M) {
	fmt.Println("running handler integration tests")
	os.Exit(m.Run())
}
