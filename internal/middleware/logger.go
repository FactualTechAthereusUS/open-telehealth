package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// AccessLog is the production request logger: one structured slog line per
// request — method, path, status, duration, caller identity by user_id only.
// No bodies, no query strings (PHI-safe). Replaces gin.Logger().
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		// HAProxy polls /health constantly — logging every OK poll would drown
		// the file. Failures still log.
		if c.Request.URL.Path == "/health" && status < 400 {
			return
		}

		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"client_ip", c.ClientIP(),
		}
		if uid := GetUserIDFromContext(c); uid != "" {
			attrs = append(attrs, "user_id", uid)
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "gin_errors", c.Errors.String())
		}
		if status >= 500 {
			slog.Error("request", attrs...)
		} else if status >= 400 {
			slog.Warn("request", attrs...)
		} else {
			slog.Info("request", attrs...)
		}
	}
}

// RequestLogger is a verbose request/response logger intended for development.
// It captures and pretty-prints both the request and response bodies, so do NOT
// enable it in production unless you've vetted that no PII flows through these
// endpoints (passwords, tokens, payment data, etc.).
//
// Toggle via the LOG_REQUESTS env var.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip WebSocket upgrades — they hijack the connection and break the wrapper.
		if c.Request.Header.Get("Upgrade") == "websocket" {
			c.Next()
			return
		}

		start := time.Now()

		var requestBody []byte
		if c.Request.Body != nil {
			requestBody, _ = io.ReadAll(c.Request.Body)
			c.Request.Body = io.NopCloser(bytes.NewBuffer(requestBody))
		}

		w := &responseWriter{body: &bytes.Buffer{}, ResponseWriter: c.Writer}
		c.Writer = w

		c.Next()

		duration := time.Since(start)

		log.Printf("\n========== REQUEST ==========\n"+
			"Time: %s\n"+
			"Method: %s\n"+
			"Path: %s\n"+
			"Status: %d\n"+
			"Duration: %v\n"+
			"Client IP: %s\n"+
			"User Agent: %s\n",
			start.Format(time.RFC3339),
			c.Request.Method,
			c.Request.URL.Path,
			c.Writer.Status(),
			duration,
			c.ClientIP(),
			c.Request.UserAgent(),
		)

		if len(requestBody) > 0 {
			log.Printf("Request Body:\n%s\n", prettyJSON(requestBody))
		}

		if w.body.Len() > 0 {
			log.Printf("Response Body:\n%s\n", prettyJSON(w.body.Bytes()))
		}

		log.Printf("=============================\n")
	}
}

type responseWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w responseWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func prettyJSON(data []byte) string {
	var buf bytes.Buffer
	if err := json.Indent(&buf, data, "", "  "); err != nil {
		return string(data)
	}
	return buf.String()
}
