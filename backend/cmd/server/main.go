package main

import (
	"log"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gitksusa/salon-reserve/backend/internal/database"
	"github.com/gitksusa/salon-reserve/backend/internal/handler"
	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

func main() {
	jwtKey := []byte(os.Getenv("JWT_SECRET"))
	if len(jwtKey) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 characters")
	}

	db := database.InitDB()

	userRepo := repository.NewUserRepository(db)
	tenantRepo := repository.NewTenantRepository(db)
	publicRepo := repository.NewPublicRepository(db)
	menuRepo := repository.NewMenuRepository(db)

	cookieDomain := os.Getenv("COOKIE_DOMAIN")
	cookieSecure := os.Getenv("APP_ENV") == "production"

	authHandler := handler.NewAuthHandler(userRepo, tenantRepo, jwtKey, cookieDomain, cookieSecure)
	tenantHandler := handler.NewTenantHandler()
	publicHandler := handler.NewPublicHandler(publicRepo, time.Now)
	menuHandler := handler.NewMenuHandler(menuRepo)

	router := gin.New()
	// Query strings are not logged: they can hold anything a visitor typed
	router.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true}), gin.Recovery())

	trustedProxies := parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	if err := router.SetTrustedProxies(trustedProxies); err != nil {
		log.Fatalf("failed to set trusted proxies: %v", err)
	}

	router.GET("/healthz", handler.Health)

	api := router.Group("/api")
	{
		public := api.Group("/public")
		{
			public.GET("/tenants/:slug", publicHandler.GetTenant)
			public.GET("/tenants/:slug/availability", publicHandler.GetAvailability)
			public.POST("/tenants/:slug/reservations", publicHandler.CreateReservation)
		}

		auth := api.Group("/auth")
		{
			auth.POST("/login", authHandler.Login)
			auth.POST("/logout", authHandler.Logout)
		}

		requireAuth := middleware.RequireAuth(userRepo, jwtKey)

		authorized := api.Group("")
		authorized.Use(requireAuth)
		{
			authorized.GET("/auth/me", authHandler.Me)
			authorized.GET("/admin/tenants/:slug",
				middleware.RequireTenant(tenantRepo),
				tenantHandler.Dashboard,
			)

			adminMenus := authorized.Group("/admin/tenants/:slug",
				middleware.RequireTenant(tenantRepo),
			)
			adminMenus.GET("/menus", menuHandler.ListMenus)
			adminMenus.POST("/menus", menuHandler.CreateMenu)
			adminMenus.PUT("/menus/:menuId", menuHandler.UpdateMenu)
		}
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("server starting on :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func parseTrustedProxies(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}
