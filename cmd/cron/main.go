// Command cron 是定时任务入口：汇率同步、分账跑批、榜单快照、Feed 热度重算、清理。
// 骨架阶段只提供单实例循环与退出控制；分布式锁在接入具体任务时补上。
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/secret-garden/secret-garden/internal/app"
)

func main() {
	if err := run(); err != nil {
		slog.Error("cron 启动失败", slog.Any("err", err))
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rt, err := app.NewRuntime(ctx, "cron")
	if err != nil {
		return err
	}
	defer rt.Close()

	// jobs 为空：任务按架构 §12 的阶段逐步注册，注册时需带 Redis 分布式锁。
	rt.Logger.Info("cron 已启动（未注册定时任务）")

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			rt.Logger.Info("cron 收到退出信号")
			return nil
		case <-ticker.C:
			rt.Logger.Debug("cron tick：当前没有待执行任务")
		}
	}
}
