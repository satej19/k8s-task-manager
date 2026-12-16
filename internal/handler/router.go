// Package handler exposes HTTP handlers and the Gin router.
package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/satej19/k8s-task-manager/internal/middleware"
)

// NewRouter builds the HTTP router. checks are readiness probes; pass none
// until dependencies such as PostgreSQL are wired.
func NewRouter(logger *slog.Logger, checks ...Check) *gin.Engine {
	if logger == nil {
		logger = slog.Default()
	}

	engine := gin.New()
	engine.Use(middleware.Recovery(logger))
	engine.Use(middleware.RequestID())
	engine.Use(middleware.AccessLog(logger))

	health := newHealthHandler(logger, checks)
	engine.GET("/healthz", health.live)
	engine.GET("/readyz", health.ready)

	engine.NoRoute(func(c *gin.Context) {
		middleware.WriteError(c, http.StatusNotFound, "not_found", "route not found")
	})
	engine.NoMethod(func(c *gin.Context) {
		middleware.WriteError(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})

	return engine
}
