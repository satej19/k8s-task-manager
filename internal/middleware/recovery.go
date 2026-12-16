package middleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

// Recovery converts panics into a JSON 500 response and logs the panic.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic recovered",
					"panic", recovered,
					"method", c.Request.Method,
					"path", c.Request.URL.Path,
					"request_id", RequestIDFrom(c),
				)
				WriteInternalError(c)
			}
		}()
		c.Next()
	}
}
