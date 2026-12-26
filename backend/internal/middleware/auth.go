package middleware

import (
	"database/sql"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

const ContextKeyUser = "authedUser"
const ContextKeyTenant = "authedTenant"
const CookieName = "session"

type Claims struct {
	jwt.RegisteredClaims
}

func RequireAuth(userRepo repository.UserRepository, jwtKey []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr, err := c.Cookie(CookieName)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
			return
		}

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(
			tokenStr,
			claims,
			func(t *jwt.Token) (any, error) {
				return jwtKey, nil
			},
			jwt.WithValidMethods([]string{"HS256"}),
			jwt.WithExpirationRequired(),
		)
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
			return
		}

		userID := claims.Subject
		if userID == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
			return
		}

		user, err := userRepo.GetEnabledUserByID(c.Request.Context(), userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
			} else {
				log.Printf("auth middleware db error: %v", err)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラー"})
			}
			return
		}

		c.Set(ContextKeyUser, user)
		c.Next()
	}
}

func RequireTenant(tenantRepo repository.TenantRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := c.MustGet(ContextKeyUser).(*model.User)
		if !ok || user == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
			return
		}

		slug := c.Param("slug")
		tenant, err := tenantRepo.GetTenantForMember(c.Request.Context(), slug, user.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found"})
			} else {
				log.Printf("tenant middleware db error: %v", err)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラー"})
			}
			return
		}

		c.Set(ContextKeyTenant, tenant)
		c.Next()
	}
}
