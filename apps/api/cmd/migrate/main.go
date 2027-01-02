// Command migrate 對 PostgreSQL 執行 goose migration。
//
// migration 檔以 embed 編進執行檔（見 package db），所以正式環境可以用同一份映像檔執行，
// 不需要另外安裝 goose CLI。只依賴 pgx 一種 driver，不會把 goose CLI 內建的
// MySQL、SQLite 等 driver 都拉進來。
//
// 用法（在 apps/api 目錄下；本機通常透過 make migrate）：
//
//	MIGRATE_DATABASE_URL=postgres://... go run ./cmd/migrate up
//	MIGRATE_DATABASE_URL=postgres://... go run ./cmd/migrate down
//	MIGRATE_DATABASE_URL=postgres://... go run ./cmd/migrate status
//	go run ./cmd/migrate create add_menu_items
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"syscall"

	_ "github.com/jackc/pgx/v5/stdlib" // 註冊 database/sql 的 "pgx" driver
	"github.com/pressly/goose/v3"

	"github.com/Alanwei0502/takotable/apps/api/db"
)

// sourceDir 是 create 寫入新 migration 檔的位置，相對於 apps/api。
const sourceDir = "db/migrations"

// migrationName 限制 migration 名稱：會變成檔名的一部分，只允許小寫英文、數字與底線。
var migrationName = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)

// create 在 dir 建立下一個流水號的 SQL migration 檔。
func create(dir, name string) error {
	if !migrationName.MatchString(name) {
		return fmt.Errorf("migration 名稱 %q 只能用小寫英文、數字與底線，例如 add_menu_items", name)
	}
	// 目錄是相對路徑：不在 apps/api 下執行，就會找不到（或寫到錯的地方）。
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("找不到 %s：請在 apps/api 目錄下執行，或在 repo 根目錄用 make migrate-new", dir)
	}
	goose.SetSequential(true)
	return goose.Create(nil, dir, name, "sql")
}

const usage = `用法：migrate <指令> [參數]

指令：
  up              套用所有尚未執行的 migration
  up-by-one       只套用下一個 migration
  down            回復最近一個 migration
  status          列出每個 migration 是否已套用
  version         印出資料庫目前的版本
  create <名稱>   在 db/migrations 建立新的 SQL migration 檔（不需要資料庫）

除了 create 以外都要設定 MIGRATE_DATABASE_URL（資料表擁有者的帳號，不是 API 用的 takotable_app）。
有設定 APP_DATABASE_PASSWORD 時，up 完成後會讓 takotable_app 可以用這個密碼登入。
make migrate 會在 api 容器裡執行，那裡已經設定好指向本機開發資料庫的值。`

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
		if len(rest) != 1 || rest[0] == "" {
			return errors.New("請指定名稱：make migrate-new name=add_menu_items（或 migrate create add_menu_items）")
		}
		return create(sourceDir, rest[0])
	case "up", "up-by-one", "down", "status", "version":
	default:
		return fmt.Errorf("不支援的指令 %q\n\n%s", command, usage)
	}

	dsn := os.Getenv("MIGRATE_DATABASE_URL")
	if dsn == "" {
		return errors.New("沒有設定 MIGRATE_DATABASE_URL")
	}

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("開啟資料庫連線失敗：%w", err)
	}
	// 指令跑完程式就結束，關閉連線失敗也沒有能補救的事，明確忽略這個錯誤。
	defer func() { _ = sqlDB.Close() }()

	goose.SetBaseFS(db.Migrations)
	if err := goose.SetDialect(string(goose.DialectPostgres)); err != nil {
		return err
	}

	// 收到 Ctrl+C 時取消，goose 會讓進行中的 migration 交易 rollback。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := goose.RunContext(ctx, command, sqlDB, "migrations", rest...); err != nil {
		return err
	}
	if password := os.Getenv("APP_DATABASE_PASSWORD"); command == "up" && password != "" {
		return allowAppLogin(ctx, sqlDB, password)
	}
	return nil
}

// allowAppLogin 讓 API 使用的 takotable_app 角色可以用密碼登入。
// 密碼不能寫在公開的 migration 裡，所以在套用完之後才設定；重複執行只是把密碼設成一樣的值。
func allowAppLogin(ctx context.Context, sqlDB *sql.DB, password string) error {
	// ALTER ROLE 不接受參數，先請 PostgreSQL 用 %L 把密碼加上引號與跳脫，再執行組好的指令。
	var statement string
	err := sqlDB.QueryRowContext(ctx,
		"SELECT format('ALTER ROLE takotable_app LOGIN PASSWORD %L', $1::text)", password).Scan(&statement)
	if err != nil {
		return fmt.Errorf("準備 takotable_app 的登入設定失敗：%w", err)
	}
	if _, err := sqlDB.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("設定 takotable_app 的登入密碼失敗：%w", err)
	}
	return nil
}
