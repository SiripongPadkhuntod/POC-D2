package httptransport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"poc-d2/source-registry/internal/application"
	"poc-d2/source-registry/internal/domain"
)

type Handler struct {
	registry    *application.Registry
	streamStats *application.StreamStatsService
}

func NewHandler(registry *application.Registry, streamStats *application.StreamStatsService, logger *slog.Logger, health gin.HandlerFunc) http.Handler {
	h := &Handler{registry: registry, streamStats: streamStats}

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	// Logger middleware
	router.Use(func(c *gin.Context) {
		started := time.Now()
		c.Next()
		logger.Info("request", "method", c.Request.Method, "path", c.Request.URL.Path, "duration", time.Since(started), "status", c.Writer.Status())
	})

	// Recovery middleware
	router.Use(gin.Recovery())

	// CORS middleware
	router.Use(cors.New(cors.Config{
		AllowAllOrigins:  true,
		AllowMethods:     []string{"GET", "POST", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Content-Type"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	router.GET("/healthz", health)

	api := router.Group("/api")
	{
		api.GET("/sources", h.list)
		api.POST("/sources", h.upsert)
		api.DELETE("/sources", h.delete)
		api.GET("/stream-stats", h.stats)
		api.GET("/getStatCount.jsp", h.stats)
	}

	return router
}

func (h *Handler) stats(c *gin.Context) {
	c.JSON(http.StatusOK, h.streamStats.Snapshot(c.Request.Context()))
}

func (h *Handler) list(c *gin.Context) {
	studioID, err := domain.StudioID(c.Query("studioId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	items, err := h.registry.List(c.Request.Context(), studioID)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "source storage unavailable"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"sources": items})
}

func (h *Handler) upsert(c *gin.Context) {
	var source domain.Source
	if err := c.ShouldBindJSON(&source); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}

	if err := h.registry.Register(c.Request.Context(), source); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) delete(c *gin.Context) {
	studioID, err := domain.StudioID(c.Query("studioId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	id := domain.Clean(c.Query("id"), 128)
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	if err := h.registry.Delete(c.Request.Context(), studioID, id); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "source storage unavailable"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}
