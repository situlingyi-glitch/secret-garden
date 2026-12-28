// Package db 负责 Postgres 连接池的创建与健康检查。
// 数据访问使用 sqlc + pgx 的既定选型，本包只提供池，不封装业务查询。
package db

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/secret-garden/secret-garden/internal/platform/config"
)

// New 创建连接池并做一次连通性探测；失败立即返回，避免半可用状态。
func New(ctx context.Context, cfg config.DBConfig, log *slog.Logger) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("db: 解析 DSN 失败: %w", err)
	}
	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("db: 创建连接池失败: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: 连通性检查失败: %w", err)
	}

	log.Info("postgres 连接池就绪", slog.Int("max_conns", int(cfg.MaxConns)))
	return pool, nil
}
