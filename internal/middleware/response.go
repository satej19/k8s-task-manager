package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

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
