// Package config 负责加载进程配置。
// 配置来源优先级：环境变量 > .env 文件（仅本地开发）> 代码内默认值。
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config 是一个进程所需的全部配置。骨架阶段只包含基础设施必需项，
// 业务配置（套餐、价格、渠道开关等）一律走数据库，不进环境变量。
type Config struct {
	Env           string
	MigrationsDir string
	// PlayTokenSecret 用于 HS256 签发 playToken 与试算令牌（生产必须由 KMS/环境注入）。
	PlayTokenSecret string
	Log             LogConfig
	HTTP            HTTPConfig
	DB              DBConfig
	Redis           RedisConfig
}

// LogConfig 日志相关配置。
type LogConfig struct {
	Level  string // debug | info | warn | error
	Format string // json | text
}

// HTTPConfig HTTP 服务配置。
type HTTPConfig struct {
	Addr            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
}

// DBConfig Postgres 连接配置。
type DBConfig struct {
	DSN             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	ConnectTimeout  time.Duration
}

// RedisConfig Redis 连接配置。
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	Timeout  time.Duration
}

// Load 读取配置并做最小校验。缺少必要项时立即失败，避免带病启动。
func Load() (*Config, error) {
	// 本地开发从 .env 读取；文件不存在或 CI 环境均不视为错误。
	_ = godotenv.Load(".env")

	cfg := &Config{
		Env:             getString("APP_ENV", "local"),
		MigrationsDir:   getString("MIGRATIONS_DIR", "./migrations"),
		PlayTokenSecret: getString("PLAY_TOKEN_SECRET", "dev-play-token-secret-change-me"),
		Log: LogConfig{
			Level:  getString("LOG_LEVEL", "info"),
			Format: getString("LOG_FORMAT", "json"),
		},
		HTTP: HTTPConfig{
			Addr:            getString("HTTP_ADDR", ":8080"),
			ReadTimeout:     getDuration("HTTP_READ_TIMEOUT", 10*time.Second),
			WriteTimeout:    getDuration("HTTP_WRITE_TIMEOUT", 20*time.Second),
			IdleTimeout:     getDuration("HTTP_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout: getDuration("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second),
		},
		DB: DBConfig{
			DSN:             getString("DB_DSN", "postgres://secret_garden:secret_garden@localhost:5432/secret_garden?sslmode=disable"),
			MaxConns:        int32(getInt("DB_MAX_CONNS", 20)),
			MinConns:        int32(getInt("DB_MIN_CONNS", 2)),
			MaxConnLifetime: getDuration("DB_MAX_CONN_LIFETIME", time.Hour),
			ConnectTimeout:  getDuration("DB_CONNECT_TIMEOUT", 5*time.Second),
		},
		Redis: RedisConfig{
			Addr:     getString("REDIS_ADDR", "localhost:6379"),
			Password: getString("REDIS_PASSWORD", ""),
			DB:       getInt("REDIS_DB", 0),
			Timeout:  getDuration("REDIS_TIMEOUT", 3*time.Second),
		},
	}

	if cfg.DB.DSN == "" {
		return nil, fmt.Errorf("config: DB_DSN 不能为空")
	}
	if cfg.PlayTokenSecret == "" {
		return nil, fmt.Errorf("config: PLAY_TOKEN_SECRET 不能为空")
	}
	if cfg.Redis.Addr == "" {
		return nil, fmt.Errorf("config: REDIS_ADDR 不能为空")
	}
	return cfg, nil
}

// IsLocal 用于决定是否输出调试日志或放宽校验。
func (c *Config) IsLocal() bool {
	return c.Env == "local" || c.Env == "dev"
}

func getString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
