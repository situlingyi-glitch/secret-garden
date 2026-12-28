// Command api 是同步链路入口：读接口、下单、解锁、任务提交、后台写。
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/secret-garden/secret-garden/internal/app"
	"github.com/secret-garden/secret-garden/internal/platform/httpserver"
	"github.com/secret-garden/secret-garden/internal/transport/httpapi"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api 启动失败", slog.Any("err", err))
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rt, err := app.NewRuntime(ctx, "api")
	if err != nil {
		return err
	}
	defer rt.Close()

	router := httpapi.New(httpapi.Options{
		Logger: rt.Logger,
		Modules: app.NewModules(app.Dependencies{
			DB:          rt.DB,
			TokenSecret: rt.Config.PlayTokenSecret,
		}),
		Debug: rt.Config.IsLocal(),
		Readiness: []httpserver.Dependency{
			{Name: "postgres", Ping: rt.DB.Ping},
			{Name: "redis", Ping: func(ctx context.Context) error { return rt.Redis.Ping(ctx).Err() }},
		},
	})
	srv := httpserver.New(rt.Config.HTTP, router, rt.Logger)

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start() }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		rt.Logger.Info("收到退出信号，开始优雅关闭")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), rt.Config.HTTP.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
