// Command migrate 是数据库迁移工具，基于 golang-migrate 的 expand/contract 约定。
// 用法：
//
//	go run ./cmd/migrate -direction up            # 应用全部未执行迁移
//	go run ./cmd/migrate -direction down -steps 1 # 回滚最近 1 个迁移
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"github.com/secret-garden/secret-garden/internal/platform/config"
)

func main() {
	direction := flag.String("direction", "up", "迁移方向：up | down")
	steps := flag.Int("steps", 0, "迁移步数；0 表示全部（up=全部升级，down=全部回滚）")
	flag.Parse()

	if err := run(*direction, *steps); err != nil {
		fmt.Fprintf(os.Stderr, "迁移失败: %v\n", err)
		os.Exit(1)
	}
}

func run(direction string, steps int) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	m, err := migrate.New("file://"+cfg.MigrationsDir, cfg.DB.DSN)
	if err != nil {
		return fmt.Errorf("初始化迁移器失败: %w", err)
	}
	defer func() {
		// Close 返回 source 与 database 两个错误，迁移主流程只关心前者。
		_, _ = m.Close()
	}()

	switch direction {
	case "up":
		if steps > 0 {
			err = m.Steps(steps)
		} else {
			err = m.Up()
		}
	case "down":
		if steps > 0 {
			err = m.Steps(-steps)
		} else {
			err = m.Down()
		}
	default:
		return fmt.Errorf("不支持的迁移方向 %q（可选 up / down）", direction)
	}

	if errors.Is(err, migrate.ErrNoChange) {
		fmt.Println("数据库已是最新版本，无需迁移")
		return nil
	}
	// 回滚到基线后 golang-migrate 会返回 ErrNilVersion，这属于正常终态。
	if errors.Is(err, migrate.ErrNilVersion) {
		fmt.Println("已回滚到基线版本")
		return nil
	}
	if err != nil {
		return err
	}

	version, dirty, verr := m.Version()
	if errors.Is(verr, migrate.ErrNilVersion) {
		fmt.Println("迁移完成：当前无已应用的迁移（基线）")
		return nil
	}
	if verr != nil {
		return verr
	}
	fmt.Printf("迁移完成：version=%d dirty=%v\n", version, dirty)
	return nil
}
