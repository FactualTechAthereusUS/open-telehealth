package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"

	"github.com/gin-gonic/gin"
)

// Recovery returns the panic-recovery middleware. Mount this FIRST on the
// router so it catches panics from every other middleware.
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				stack := debug.Stack()

				logPanic(c, err, stack)

				c.Abort()

				c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(
					http.StatusInternalServerError,
					"An unexpected error occurred",
					dto.ErrCodeInternalError,
					"Please try again later. If the problem persists, contact support.",
				))
			}
		}()

		c.Next()
	}
}

func logPanic(c *gin.Context, err interface{}, stack []byte) {
	attrs := []any{
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"client_ip", c.ClientIP(),
		"user_agent", truncateString(c.Request.UserAgent(), 50),
		"panic", fmt.Sprintf("%v", err),
		"stack", string(stack),
	}
	if userID := GetUserIDFromContext(c); userID != "" {
		attrs = append(attrs, "user_id", userID)
	}
	slog.Error("panic recovered", attrs...)
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
