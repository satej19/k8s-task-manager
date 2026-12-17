// Package handler exposes HTTP handlers and the Gin router.
package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/satej19/k8s-task-manager/internal/middleware"
	"github.com/satej19/k8s-task-manager/internal/service"
)

// RouterDeps holds optional service dependencies for the HTTP router.
type RouterDeps struct {
	Auth   *service.AuthService
	Tasks  *service.TaskService
	Tokens middleware.TokenVerifier
}

// NewRouter builds the HTTP router. checks are readiness probes.
func NewRouter(logger *slog.Logger, checks ...Check) *gin.Engine {
	return NewRouterWithDeps(logger, RouterDeps{}, checks...)
}

// NewRouterWithDeps builds the HTTP router with service dependencies and readiness probes.
func NewRouterWithDeps(logger *slog.Logger, deps RouterDeps, checks ...Check) *gin.Engine {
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

	if deps.Auth != nil || (deps.Tasks != nil && deps.Tokens != nil) {
		v1 := engine.Group("/api/v1")
		if deps.Auth != nil {
			authHandler := newAuthHandler(deps.Auth, logger)
			authGroup := v1.Group("/auth")
			authGroup.POST("/register", authHandler.register)
			authGroup.POST("/login", authHandler.login)
		}
		if deps.Tasks != nil && deps.Tokens != nil {
			taskHandler := newTaskHandler(deps.Tasks, logger)
			tasksGroup := v1.Group("/tasks", middleware.Auth(deps.Tokens))
			tasksGroup.POST("", taskHandler.create)
			tasksGroup.GET("", taskHandler.list)
			tasksGroup.GET("/:id", taskHandler.getByID)
			tasksGroup.PUT("/:id", taskHandler.update)
			tasksGroup.DELETE("/:id", taskHandler.delete)
		}
	}

	engine.NoRoute(func(c *gin.Context) {
		middleware.WriteError(c, http.StatusNotFound, "not_found", "route not found")
	})
	engine.NoMethod(func(c *gin.Context) {
		middleware.WriteError(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})

	return engine
}
