// Package logger 提供结构化日志（slog）。字段口径对齐架构 §11.1：
// ts / level / service / env / trace_id / request_id / country / user_id / route / status / latency_ms。
package logger

import (
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/secret-garden/secret-garden/internal/platform/config"
)

// New 按配置构造 logger。未知级别回退 info，未知格式回退 JSON。
func New(cfg config.LogConfig, env, service string) *slog.Logger {
	return newWithWriter(cfg, env, service, os.Stdout)
}

func newWithWriter(cfg config.LogConfig, env, service string, w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(cfg.Level)}

	var handler slog.Handler
	if strings.EqualFold(cfg.Format, "text") {
		handler = slog.NewTextHandler(w, opts)
	} else {
		handler = slog.NewJSONHandler(w, opts)
	}
	return slog.New(handler).With(
		slog.String("service", service),
		slog.String("env", env),
	)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
