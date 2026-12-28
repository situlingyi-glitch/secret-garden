package httpserver

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// RequestID 为每个请求注入 request_id：优先使用网关传入的 X-Request-Id，
// 缺省时本地生成，并回写到响应头，便于客户端与日志对账。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-Id")
		if requestID == "" {
			requestID = newRequestID()
		}
		c.Set(RequestIDKey, requestID)
		c.Header("X-Request-Id", requestID)
		c.Next()
	}
}

// AccessLog 输出结构化访问日志，字段口径对齐架构 §11.1。
func AccessLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		log.InfoContext(c.Request.Context(), "http 请求",
			slog.String("request_id", c.GetString(RequestIDKey)),
			slog.String("method", c.Request.Method),
			slog.String("route", route),
			slog.String("path", c.Request.URL.Path),
			slog.String("country", c.GetHeader("X-Country")),
			slog.Int("status", c.Writer.Status()),
			slog.Int64("latency_ms", time.Since(start).Milliseconds()),
		)
	}
}

// Recovery 捕获 panic，返回统一 500 响应，避免进程退出与堆栈泄露。
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				log.ErrorContext(c.Request.Context(), "panic 已恢复",
					slog.String("request_id", c.GetString(RequestIDKey)),
					slog.String("route", c.FullPath()),
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)
				Fail(c, apperr.Internal(nil))
			}
		}()
		c.Next()
	}
}

func newRequestID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "req_" + time.Now().UTC().Format("20060102150405.000000")
	}
	return "req_" + hex.EncodeToString(buf)
}
