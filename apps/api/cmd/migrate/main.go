// Command migrate 對 PostgreSQL 執行 goose migration。
//
// migration 檔以 embed 編進執行檔（見 package db），所以正式環境可以用同一份映像檔執行，
// 不需要另外安裝 goose CLI。只依賴 pgx 一種 driver，不會把 goose CLI 內建的
// MySQL、SQLite 等 driver 都拉進來。
//
// 用法（在 apps/api 目錄下；本機通常透過 make migrate）：
//
//	DATABASE_URL=postgres://... go run ./cmd/migrate up
//	DATABASE_URL=postgres://... go run ./cmd/migrate down
//	DATABASE_URL=postgres://... go run ./cmd/migrate status
//	go run ./cmd/migrate create add_menu_items
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	_ "github.com/jackc/pgx/v5/stdlib" // 註冊 database/sql 的 "pgx" driver
	"github.com/pressly/goose/v3"

	"github.com/Alanwei0502/Point-Pro/apps/api/db"
)

// sourceDir 是 create 寫入新 migration 檔的位置，相對於 apps/api。
const sourceDir = "db/migrations"

const usage = `用法：migrate <指令> [參數]

指令：
  up              套用所有尚未執行的 migration
  up-by-one       只套用下一個 migration
  down            回復最近一個 migration
  status          列出每個 migration 是否已套用
  version         印出資料庫目前的版本
  create <名稱>   在 db/migrations 建立新的 SQL migration 檔（不需要資料庫）

除了 create 以外都要設定 DATABASE_URL，例如：
  postgres://pointpro:pointpro@localhost:5432/pointpro?sslmode=disable`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	command, rest := args[0], args[1:]

	// 檔名用 00001、00002 這種流水號，而不是時間戳記：
	// 合併順序一目了然，兩個分支同時新增 migration 時也會在 code review 時就撞名、被發現。
	goose.SetSequential(true)

	switch command {
	case "create":
		if len(rest) != 1 {
			return errors.New("用法：migrate create <名稱>，例如 migrate create add_menu_items")
		}
		return goose.Create(nil, sourceDir, rest[0], "sql")
	case "up", "up-by-one", "down", "status", "version":
	default:
		return fmt.Errorf("不支援的指令 %q\n\n%s", command, usage)
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("沒有設定 DATABASE_URL")
	}

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("開啟資料庫連線失敗：%w", err)
	}
	defer sqlDB.Close()

	goose.SetBaseFS(db.Migrations)
	if err := goose.SetDialect(string(goose.DialectPostgres)); err != nil {
		return err
	}

	// 收到 Ctrl+C 時取消，goose 會讓進行中的 migration 交易 rollback。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return goose.RunContext(ctx, command, sqlDB, "migrations", rest...)
}
