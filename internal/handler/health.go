package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const readinessTimeout = 2 * time.Second

// Check is a named dependency probe used by the readiness endpoint.
type Check struct {
	Name string
	Func func(context.Context) error
}

type healthResponse struct {
	Status string        `json:"status"`
	Checks []checkResult `json:"checks,omitempty"`
}

type checkResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type healthHandler struct {
	logger *slog.Logger
	checks []Check
}

func newHealthHandler(logger *slog.Logger, checks []Check) healthHandler {
	return healthHandler{logger: logger, checks: checks}
}

func (h healthHandler) live(c *gin.Context) {
	c.JSON(http.StatusOK, healthResponse{Status: "ok"})
}

func (h healthHandler) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
	defer cancel()

	results := make([]checkResult, 0, len(h.checks))
	ready := true
	for _, check := range h.checks {
		result := checkResult{Name: check.Name, Status: "up"}
		if err := check.Func(ctx); err != nil {
			ready = false
			result.Status = "down"
			h.logger.Error("readiness check failed", "check", check.Name, "error", err)
		}
		results = append(results, result)
	}

	status := http.StatusOK
	body := healthResponse{Status: "ready", Checks: results}
	if !ready {
		status = http.StatusServiceUnavailable
		body.Status = "not_ready"
	}
	c.JSON(status, body)
}
