// Package httpserver 提供 HTTP 服务的通用能力：统一响应结构、请求上下文、
// 中间件与优雅关闭。业务路由由 internal/transport/httpapi 注册。
package httpserver

import (
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// RequestIDKey 是请求 ID 在 gin.Context 中的键。
const RequestIDKey = "request_id"

// Envelope 是全站统一响应结构（API-OUTLINE §1.2）。
type Envelope struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Data       any    `json:"data,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
	ServerTime string `json:"server_time"`
}

// OK 返回成功响应，HTTP 200 + code=OK。
func OK(c *gin.Context, data any) {
	c.JSON(nethttp.StatusOK, Envelope{
		Code:       "OK",
		Message:    "",
		Data:       data,
		RequestID:  c.GetString(RequestIDKey),
		ServerTime: time.Now().UTC().Format(time.RFC3339),
	})
}

// Fail 将错误统一渲染为响应结构。非 *apperr.Error 一律按内部错误处理，
// 避免把底层错误细节泄露给前端。
func Fail(c *gin.Context, err error) {
	appErr, ok := apperr.As(err)
	if !ok {
		slog.ErrorContext(c.Request.Context(), "未归类的内部错误",
			slog.String("request_id", c.GetString(RequestIDKey)),
			slog.String("route", c.FullPath()),
			slog.Any("err", err),
		)
		appErr = apperr.Internal(err)
	}
	c.AbortWithStatusJSON(appErr.Status, Envelope{
		Code:       appErr.Code,
		Message:    appErr.Message,
		Data:       appErr.Data,
		RequestID:  c.GetString(RequestIDKey),
		ServerTime: time.Now().UTC().Format(time.RFC3339),
	})
}
