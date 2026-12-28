package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// 清空可能影响断言的关键变量，验证默认值可用。
	for _, k := range []string{"DB_DSN", "REDIS_ADDR", "HTTP_ADDR", "LOG_LEVEL", "APP_ENV", "HTTP_READ_TIMEOUT"} {
		t.Setenv(k, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() 期望成功，实际错误: %v", err)
	}
	if cfg.Env != "local" {
		t.Errorf("Env = %q, 期望 local", cfg.Env)
	}
	if cfg.HTTP.Addr != ":8080" {
		t.Errorf("HTTP.Addr = %q, 期望 :8080", cfg.HTTP.Addr)
	}
	if cfg.HTTP.ReadTimeout != 10*time.Second {
		t.Errorf("HTTP.ReadTimeout = %v, 期望 10s", cfg.HTTP.ReadTimeout)
	}
	if cfg.DB.DSN == "" || cfg.Redis.Addr == "" {
		t.Error("DB DSN 与 Redis 地址应有默认值")
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("HTTP_READ_TIMEOUT", "3s")
	t.Setenv("DB_MAX_CONNS", "7")
	t.Setenv("REDIS_DB", "2")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() 期望成功，实际错误: %v", err)
	}
	if cfg.Env != "staging" || cfg.Log.Level != "debug" || cfg.HTTP.Addr != ":9090" {
		t.Errorf("环境变量未生效: %+v", cfg)
	}
	if cfg.HTTP.ReadTimeout != 3*time.Second {
		t.Errorf("HTTP.ReadTimeout = %v, 期望 3s", cfg.HTTP.ReadTimeout)
	}
	if cfg.DB.MaxConns != 7 || cfg.Redis.DB != 2 {
		t.Errorf("数值型配置未生效: maxConns=%d redisDB=%d", cfg.DB.MaxConns, cfg.Redis.DB)
	}
}
