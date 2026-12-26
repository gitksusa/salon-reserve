package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gitksusa/salon-reserve/backend/internal/middleware"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

type TenantHandler struct{}

func NewTenantHandler() *TenantHandler {
	return &TenantHandler{}
}

func (h *TenantHandler) Dashboard(c *gin.Context) {
	user := c.MustGet(middleware.ContextKeyUser).(*model.User)
	tenant := c.MustGet(middleware.ContextKeyTenant).(*model.Tenant)

	c.JSON(http.StatusOK, gin.H{
		"tenant": gin.H{
			"id":   tenant.ID,
			"slug": tenant.Slug,
			"name": tenant.Name,
		},
		"user": gin.H{
			"id":   user.ID,
			"name": user.Name,
		},
	})
}
