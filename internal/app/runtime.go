package app

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/secret-garden/secret-garden/internal/platform/config"
	"github.com/secret-garden/secret-garden/internal/platform/db"
	"github.com/secret-garden/secret-garden/internal/platform/logger"
	redisplatform "github.com/secret-garden/secret-garden/internal/platform/redis"
)

// Runtime 是 api / worker / cron 三个入口共享的启动依赖。
type Runtime struct {
	Config *config.Config
	Logger *slog.Logger
	DB     *pgxpool.Pool
	Redis  *goredis.Client
}

// NewRuntime 加载配置并连接 Postgres / Redis。任一依赖不可用即启动失败。
// serviceName 用于日志中的 service 字段（api / worker / cron）。
func NewRuntime(ctx context.Context, serviceName string) (*Runtime, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	log := logger.New(cfg.Log, cfg.Env, serviceName)
	log.Info("配置加载完成", slog.String("migrations_dir", cfg.MigrationsDir))

	pool, err := db.New(ctx, cfg.DB, log)
	if err != nil {
		return nil, err
	}

	rdb, err := redisplatform.New(ctx, cfg.Redis, log)
	if err != nil {
		pool.Close()
		return nil, err
	}

	return &Runtime{Config: cfg, Logger: log, DB: pool, Redis: rdb}, nil
}

// Close 释放依赖；顺序与创建相反。
func (r *Runtime) Close() {
	if r.Redis != nil {
		_ = r.Redis.Close()
	}
	if r.DB != nil {
		r.DB.Close()
	}
}
