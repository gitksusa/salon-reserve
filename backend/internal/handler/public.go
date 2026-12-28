package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gitksusa/salon-reserve/backend/internal/repository"
)

type PublicHandler struct {
	repo repository.PublicRepository
}

func NewPublicHandler(repo repository.PublicRepository) *PublicHandler {
	return &PublicHandler{repo: repo}
}

func (h *PublicHandler) GetTenant(c *gin.Context) {
	slug := c.Param("slug")
	tenant, err := h.repo.GetPublicTenant(c.Request.Context(), slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		log.Printf("GetTenant %q: %v", slug, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, tenant)
}
