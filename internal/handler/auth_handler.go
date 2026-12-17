package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/satej19/k8s-task-manager/internal/middleware"
	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/service"
)

type authRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// AuthHandler serves user registration and login endpoints.
type AuthHandler struct {
	auth   *service.AuthService
	logger *slog.Logger
}

func newAuthHandler(auth *service.AuthService, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{
		auth:   auth,
		logger: logger,
	}
}

func (h *AuthHandler) register(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "bad_request", "email and password are required")
		return
	}

	res, err := h.auth.Register(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		var valErr service.ValidationError
		switch {
		case errors.As(err, &valErr):
			middleware.WriteError(c, http.StatusBadRequest, "validation_error", valErr.Message)
		case errors.Is(err, model.ErrEmailTaken):
			middleware.WriteError(c, http.StatusConflict, "conflict", "email already registered")
		default:
			h.logger.Error("register user", "error", err)
			middleware.WriteInternalError(c)
		}
		return
	}

	c.JSON(http.StatusCreated, res)
}

func (h *AuthHandler) login(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "bad_request", "email and password are required")
		return
	}

	res, err := h.auth.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "invalid email or password")
			return
		}
		h.logger.Error("login user", "error", err)
		middleware.WriteInternalError(c)
		return
	}

	c.JSON(http.StatusOK, res)
}
