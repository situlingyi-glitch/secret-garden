// Package redis 负责 Redis 客户端的创建与健康检查。
// 会话、限流、幂等键、榜单、队列后端共用同一客户端，按 key 前缀隔离。
package redis

import (
	"context"
	"fmt"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"

	"github.com/secret-garden/secret-garden/internal/platform/config"
)

// New 创建客户端并做一次 Ping。
func New(ctx context.Context, cfg config.RedisConfig, log *slog.Logger) (*goredis.Client, error) {
	client := goredis.NewClient(&goredis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  cfg.Timeout,
		ReadTimeout:  cfg.Timeout,
		WriteTimeout: cfg.Timeout,
	})

	pingCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis: 连通性检查失败: %w", err)
	}

	log.Info("redis 客户端就绪", slog.String("addr", cfg.Addr), slog.Int("db", cfg.DB))
	return client, nil
}
