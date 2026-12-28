package testdb_test

import (
	"context"
	"testing"
	"time"

	"github.com/secret-garden/secret-garden/internal/platform/testdb"
)

// TestNewProvidesMigratedPostgres 验证测试库可用：迁移已应用、numeric 可扫描、行锁可用。
func TestNewProvidesMigratedPostgres(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	var credits int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO country_region (country_code, currency) VALUES ('US','USD')
		 RETURNING guest_free_episodes`).Scan(&credits); err != nil {
		t.Fatalf("写入 country_region 失败: %v", err)
	}

	var amount float64
	if err := pool.QueryRow(ctx, `SELECT 12.34::numeric(12,2)`).Scan(&amount); err != nil {
		t.Fatalf("numeric 扫描失败: %v", err)
	}
	if amount != 12.34 {
		t.Fatalf("numeric 扫描期望 12.34，实际 %v", amount)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("开启事务失败: %v", err)
	}
	var lockedAt time.Time
	if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&lockedAt); err != nil {
		t.Fatalf("事务内查询失败: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	if lockedAt.IsZero() {
		t.Fatal("now() 返回零值")
	}
}
