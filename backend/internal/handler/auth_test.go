package handler_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/gitksusa/salon-reserve/backend/internal/handler"
	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

// --- mock implementations (login and JWT tests only — no real DB) ---

type mockUserRepo struct {
	byEmail map[string]*model.User
	byID    map[string]*model.User
}

func (m *mockUserRepo) FindUserByEmail(_ context.Context, email string) (*model.User, error) {
	u, ok := m.byEmail[email]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return u, nil
}

func (m *mockUserRepo) GetEnabledUserByID(_ context.Context, id string) (*model.User, error) {
	u, ok := m.byID[id]
	if !ok || !u.Enabled {
		return nil, sql.ErrNoRows
	}
	return u, nil
}

type mockTenantRepo struct{}

func (m *mockTenantRepo) GetTenantForMember(_ context.Context, _, _ string) (*model.Tenant, error) {
	return nil, sql.ErrNoRows
}
func (m *mockTenantRepo) ListUserTenants(_ context.Context, _ string) ([]model.TenantMembership, error) {
	return nil, nil
}

var testJWTKey = []byte("test-secret-key-32-bytes-padding!!")

func newTestRouter(userRepo repository.UserRepository) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := handler.NewAuthHandler(userRepo, &mockTenantRepo{}, testJWTKey, "", false)
	r.POST("/api/auth/login", h.Login)
	r.POST("/api/auth/logout", h.Logout)
	r.GET("/api/auth/me",
		middleware.RequireAuth(userRepo, testJWTKey),
		h.Me,
	)
	return r
}

func makeLoginBody(email, password string) *bytes.Buffer {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	return bytes.NewBuffer(b)
}

// test 1: login success and failure
func TestLogin(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-pass"), bcrypt.MinCost)
	require.NoError(t, err)

	user := &model.User{
		ID:       "user-1",
		Name:     "テストオーナー",
		Email:    "owner@example.com",
		Password: string(hash),
		Enabled:  true,
	}
	repo := &mockUserRepo{
		byEmail: map[string]*model.User{"owner@example.com": user},
		byID:    map[string]*model.User{"user-1": user},
	}
	r := newTestRouter(repo)

	t.Run("correct credentials", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
			makeLoginBody("owner@example.com", "correct-pass"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Header().Get("Set-Cookie"), middleware.CookieName)
	})

	t.Run("wrong password returns same error", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
			makeLoginBody("owner@example.com", "wrong-pass"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("unknown email returns same error", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
			makeLoginBody("nobody@example.com", "correct-pass"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid request body returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
			bytes.NewBufferString(`{"email":"not-an-email","password":""}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// test 2: unauthenticated access is rejected
func TestRequireAuth_NoToken(t *testing.T) {
	r := newTestRouter(&mockUserRepo{byEmail: map[string]*model.User{}, byID: map[string]*model.User{}})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// test 15: JWT signed with HS512 or missing expiry must be rejected
func TestJWTValidation(t *testing.T) {
	user := &model.User{
		ID:      "user-jwt",
		Name:    "JWTテスト",
		Enabled: true,
	}
	repo := &mockUserRepo{
		byEmail: map[string]*model.User{},
		byID:    map[string]*model.User{"user-jwt": user},
	}
	r := newTestRouter(repo)

	t.Run("HS512 token is rejected", func(t *testing.T) {
		claims := &middleware.Claims{
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "user-jwt",
				IssuedAt:  jwt.NewNumericDate(time.Now()),
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
		tokenStr, err := tok.SignedString(testJWTKey)
		require.NoError(t, err)

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: tokenStr})
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("token without expiry is rejected", func(t *testing.T) {
		claims := &middleware.Claims{
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:  "user-jwt",
				IssuedAt: jwt.NewNumericDate(time.Now()),
				// No ExpiresAt
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		tokenStr, err := tok.SignedString(testJWTKey)
		require.NoError(t, err)

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: tokenStr})
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
}
