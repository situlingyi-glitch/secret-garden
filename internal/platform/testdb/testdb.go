// Package testdb 为集成测试提供真实的 Postgres 实例。
//
// 口径（架构 §4.11 末段）：资金类用例必须跑在真实 PG 上以验证行锁与并发语义，
// 不接受 mock。本包默认启动内嵌 Postgres 16（二进制缓存在 ~/.embedded-postgres-go，
// 离线可用），每次调用创建一个独立数据库并执行全部迁移，测试之间互不污染。
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/fergusstrange/embedded-postgres"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	clusterOnce sync.Once
	clusterDSN  string
	clusterErr  error
)

// New 返回一个已执行全部迁移的独立数据库连接池；测试结束时自动清理。
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()

	adminDSN, err := ensureCluster()
	if err != nil {
		t.Fatalf("启动内嵌 Postgres 失败: %v", err)
	}

	name := "sg_" + randomHex(6)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatalf("连接管理库失败: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("创建测试库失败: %v", err)
	}
	_ = admin.Close(ctx)

	dsn := replaceDatabase(adminDSN, name)
	if err := applyMigrations(dsn); err != nil {
		t.Fatalf("执行迁移失败: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("创建连接池失败: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		conn, err := pgx.Connect(cleanupCtx, adminDSN)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close(cleanupCtx) }()
		_, _ = conn.Exec(cleanupCtx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	return pool
}

// ensureCluster 启动进程内唯一的内嵌 Postgres；失败信息在每次调用时返回。
// RuntimePath 用独立临时目录，避免并行/残留实例竞争同一解压目录。
func ensureCluster() (string, error) {
	clusterOnce.Do(func() {
		port, err := freePort()
		if err != nil {
			clusterErr = err
			return
		}
		runtimeDir, err := os.MkdirTemp("", "sg-pg-runtime-*")
		if err != nil {
			clusterErr = err
			return
		}
		db := embeddedpostgres.NewDatabase(
			embeddedpostgres.DefaultConfig().
				Port(port).
				Database("sg_test").
				Username("sg").
				Password("sg").
				CachePath(cacheDir()).
				RuntimePath(runtimeDir).
				Logger(io.Discard).
				StartTimeout(90 * time.Second),
		)
		if err := db.Start(); err != nil {
			clusterErr = fmt.Errorf("内嵌 Postgres 启动失败: %w", err)
			return
		}
		clusterDSN = fmt.Sprintf("postgres://sg:sg@127.0.0.1:%d/sg_test?sslmode=disable", port)
	})
	return clusterDSN, clusterErr
}

// cacheDir 是二进制压缩包缓存目录（离线环境预置了 16.4 的安装包）。
func cacheDir() string {
	if dir := os.Getenv("SG_PG_CACHE_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	return filepath.Join(home, ".embedded-postgres-go")
}

// applyMigrations 用 golang-migrate 跑全量 up，与 cmd/migrate 保持同一路径口径。
func applyMigrations(dsn string) error {
	m, err := migrate.New("file://"+migrationsDir(), dsn)
	if err != nil {
		return err
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return err
	}
	return nil
}

func migrationsDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "./migrations"
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "migrations")
}

func freePort() (uint32, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return uint32(l.Addr().(*net.TCPAddr).Port), nil
}

func replaceDatabase(dsn, name string) string {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return dsn
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, name)
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
