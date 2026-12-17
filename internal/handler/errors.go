package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/satej19/k8s-task-manager/internal/middleware"
	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/service"
	"github.com/satej19/k8s-task-manager/internal/validator"
)

func writeServiceError(c *gin.Context, logger *slog.Logger, op string, err error) {
	var valErr validator.ValidationError
	var svcValErr service.ValidationError

	switch {
	case errors.As(err, &valErr):
		middleware.WriteError(c, http.StatusBadRequest, "validation_error", valErr.Message)
	case errors.As(err, &svcValErr):
		middleware.WriteError(c, http.StatusBadRequest, "validation_error", svcValErr.Message)
	case errors.Is(err, model.ErrEmailTaken):
		middleware.WriteError(c, http.StatusConflict, "conflict", "email already registered")
	case errors.Is(err, model.ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, service.ErrInvalidCredentials):
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "invalid email or password")
	default:
		logger.Error(op, "error", err)
		middleware.WriteInternalError(c)
	}
}
