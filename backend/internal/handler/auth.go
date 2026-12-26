package handler

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

// dummyHash is compared when the email is not found, ensuring constant response
// time regardless of whether the address is registered.
const dummyHash = "$2a$10$YIyAaFe3nDiHHSBP0xZ9P.Nc8LjfKVvAvd6b8f1mQ3M5Vz0NAXJD6"

type AuthHandler struct {
	userRepo     repository.UserRepository
	tenantRepo   repository.TenantRepository
	jwtKey       []byte
	cookieDomain string
	cookieSecure bool
	tokenTTL     time.Duration
}

func NewAuthHandler(
	userRepo repository.UserRepository,
	tenantRepo repository.TenantRepository,
	jwtKey []byte,
	cookieDomain string,
	cookieSecure bool,
) *AuthHandler {
	return &AuthHandler{
		userRepo:     userRepo,
		tenantRepo:   tenantRepo,
		jwtKey:       jwtKey,
		cookieDomain: cookieDomain,
		cookieSecure: cookieSecure,
		tokenTTL:     24 * time.Hour,
	}
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "メールアドレスまたはパスワードが違います"})
		return
	}

	user, dbErr := h.userRepo.FindUserByEmail(c.Request.Context(), req.Email)

	// Always run bcrypt compare to avoid timing-based user enumeration.
	hashToCompare := dummyHash
	if dbErr == nil {
		hashToCompare = user.Password
	}
	compareErr := bcrypt.CompareHashAndPassword([]byte(hashToCompare), []byte(req.Password))

	// Unexpected DB error → 500 (before returning any auth error)
	if dbErr != nil && !errors.Is(dbErr, sql.ErrNoRows) {
		log.Printf("login db error: %v", dbErr)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラー"})
		return
	}

	// User not found, wrong password, or disabled → same 401 response
	userNotFound := errors.Is(dbErr, sql.ErrNoRows)
	userDisabled := dbErr == nil && !user.Enabled
	if userNotFound || compareErr != nil || userDisabled {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "メールアドレスまたはパスワードが違います"})
		return
	}

	tokenStr, err := h.newToken(user.ID)
	if err != nil {
		log.Printf("login token error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラー"})
		return
	}

	h.setSessionCookie(c, tokenStr, int(h.tokenTTL.Seconds()))
	c.JSON(http.StatusOK, gin.H{"name": user.Name})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	h.setSessionCookie(c, "", -1)
	c.JSON(http.StatusOK, gin.H{"message": "ログアウトしました"})
}

func (h *AuthHandler) Me(c *gin.Context) {
	user, ok := c.MustGet(middleware.ContextKeyUser).(*model.User)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
		return
	}

	tenants, err := h.tenantRepo.ListUserTenants(c.Request.Context(), user.ID)
	if err != nil {
		log.Printf("me: list tenants error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラー"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      user.ID,
		"name":    user.Name,
		"tenants": tenants,
	})
}

func (h *AuthHandler) newToken(userID string) (string, error) {
	now := time.Now()
	claims := &middleware.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(h.tokenTTL)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(h.jwtKey)
}

func (h *AuthHandler) setSessionCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		middleware.CookieName,
		value,
		maxAge,
		"/",
		h.cookieDomain,
		h.cookieSecure,
		true, // HttpOnly
	)
}
