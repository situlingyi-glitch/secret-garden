package httpserver

import (
	"context"
	"errors"
	"log/slog"
	nethttp "net/http"

	"github.com/secret-garden/secret-garden/internal/platform/config"
)

// Server 封装 net/http.Server，提供启动与优雅关闭。
type Server struct {
	srv *nethttp.Server
	log *slog.Logger
}

// New 构造 HTTP 服务；handler 由 transport 层组装。
func New(cfg config.HTTPConfig, handler nethttp.Handler, log *slog.Logger) *Server {
	return &Server{
		srv: &nethttp.Server{
			Addr:         cfg.Addr,
			Handler:      handler,
			ReadTimeout:  cfg.ReadTimeout,
			WriteTimeout: cfg.WriteTimeout,
			IdleTimeout:  cfg.IdleTimeout,
		},
		log: log,
	}
}

// Start 阻塞运行直到 Shutdown 或监听失败。
func (s *Server) Start() error {
	s.log.Info("http 服务启动", slog.String("addr", s.srv.Addr))
	err := s.srv.ListenAndServe()
	if err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown 优雅关闭，超时后强制断开。
func (s *Server) Shutdown(ctx context.Context) error {
	s.log.Info("http 服务关闭中")
	return s.srv.Shutdown(ctx)
}

// Addr 返回监听地址，供测试与日志使用。
func (s *Server) Addr() string { return s.srv.Addr }
