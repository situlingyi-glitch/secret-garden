// Command worker 是异步链路入口：AI 生成调用、转码调度、通知、对账、outbox 投递。
// 骨架阶段不注册任何队列，只保持进程生命周期与依赖连接，便于后续按队列逐个接入。
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/secret-garden/secret-garden/internal/app"
	"github.com/secret-garden/secret-garden/internal/platform/outbox"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker 启动失败", slog.Any("err", err))
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rt, err := app.NewRuntime(ctx, "worker")
	if err != nil {
		return err
	}
	defer rt.Close()

	// 骨架阶段使用空投递器：接口已定，投递实现随账本内核一起接入。
	dispatcher := outbox.NewNoopDispatcher(rt.Logger)
	rt.Logger.Info("worker 已启动（未注册任务队列）")

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			rt.Logger.Info("worker 收到退出信号")
			return nil
		case <-ticker.C:
			if _, err := dispatcher.Dispatch(ctx, 100); err != nil {
				rt.Logger.Error("outbox 投递失败", slog.Any("err", err))
			}
		}
	}
}
