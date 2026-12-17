package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// SuccessResponse is the JSON body for successful API responses.
type SuccessResponse struct {
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// WriteSuccess sends a JSON success response with a message and optional data payload.
func WriteSuccess(c *gin.Context, status int, message string, data any) {
	c.JSON(status, SuccessResponse{
		Message: message,
		Data:    data,
	})
}

// ErrorResponse is the JSON body for failed requests.
type ErrorResponse struct {
	Error APIError `json:"error"`
}

// APIError is a stable client-facing error.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WriteError sends a JSON error and stops the handler chain.
func WriteError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, ErrorResponse{
		Error: APIError{Code: code, Message: message},
	})
}

// WriteInternalError sends a generic 500 response.
func WriteInternalError(c *gin.Context) {
	WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
}
