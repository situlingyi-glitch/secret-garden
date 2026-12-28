package httpserver

import (
	"context"
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// Dependency 是就绪探针需要探测的下游依赖（Postgres、Redis 等）。
type Dependency struct {
	Name string
	Ping func(ctx context.Context) error
}

// Healthz 存活探针：进程能处理请求即返回 200，不探测下游。
func Healthz(c *gin.Context) {
	OK(c, map[string]string{"status": "ok"})
}

// Readyz 就绪探针：逐个探测下游，任一失败返回 503。
// 骨架阶段只暴露名称与状态，错误细节仅写日志，不返回给探针调用方。
func Readyz(log *slog.Logger, deps []Dependency) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()

		states := make(map[string]string, len(deps))
		ready := true
		for _, dep := range deps {
			if dep.Ping == nil {
				continue
			}
			if err := dep.Ping(ctx); err != nil {
				states[dep.Name] = "down"
				ready = false
				log.WarnContext(ctx, "就绪探针失败", slog.String("dependency", dep.Name), slog.Any("err", err))
				continue
			}
			states[dep.Name] = "ok"
		}

		if !ready {
			c.AbortWithStatusJSON(nethttp.StatusServiceUnavailable, Envelope{
				Code:       apperr.CodeNotReady,
				Message:    "依赖未就绪",
				Data:       map[string]any{"dependencies": states},
				RequestID:  c.GetString(RequestIDKey),
				ServerTime: time.Now().UTC().Format(time.RFC3339),
			})
			return
		}
		OK(c, map[string]any{"dependencies": states})
	}
}
