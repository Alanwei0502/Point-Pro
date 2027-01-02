// Package dbtest 為整合測試準備真的 PostgreSQL（用 Docker 執行）。
package dbtest

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // 註冊 database/sql 的 "pgx" driver，goose 需要
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Alanwei0502/takotable/apps/api/db"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// image 要和 docker-compose.yml、正式環境的 RDS 用同一個主要版本。
const image = "postgres:18-alpine"

// appPassword 只用在測試的容器，測試結束容器就刪除。
const appPassword = "test"

// DB 是一個已經套用所有 migration 的資料庫。
type DB struct {
	// Admin 是資料表擁有者（也是 superuser），不受 RLS 限制，用來準備測試資料。
	Admin *pgxpool.Pool
	// App 以 API 實際使用的 takotable_app 角色連線，受 RLS 限制。要驗證的行為都用這個執行。
	App *pgxpool.Pool
	// Migrations 可以套用或回復 migration。
	Migrations *goose.Provider

	dsn string
}

// New 啟動一個新的 PostgreSQL 容器，測試結束時自動刪除。
// 啟動要幾秒鐘，所以相關的測試放在同一個 Test 函式裡用 t.Run 共用；go test -short 會略過。
func New(t *testing.T) *DB {
	t.Helper()
	if testing.Short() {
		t.Skip("需要 Docker 的整合測試，-short 時略過")
	}
	ctx := t.Context()

	container, err := postgres.Run(ctx, image, postgres.BasicWaitStrategies())
	// 啟動失敗時 container 也可能已經建立，所以先登記清理再檢查錯誤。
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("啟動 PostgreSQL 容器失敗（Docker 有在執行嗎？）：%v", err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("取得連線字串失敗：%v", err)
	}

	migrations := newProvider(t, dsn)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatalf("套用 migration 失敗：%v", err)
	}

	admin := newPool(t, dsn, nil)
	// migration 建立的角色不能登入，這裡只為測試開啟。
	// 真的用這個角色登入，而不是 SET ROLE：後者可以 RESET ROLE 變回 superuser，和正式環境不同。
	if _, err := admin.Exec(ctx, "ALTER ROLE takotable_app LOGIN PASSWORD '"+appPassword+"'"); err != nil {
		t.Fatalf("開啟 takotable_app 登入失敗：%v", err)
	}
	db := &DB{Admin: admin, Migrations: migrations, dsn: dsn}
	// 只留一條連線：每次查詢都重複使用同一條，才測得到「上一個請求的品牌有沒有殘留」。
	db.App = db.AppPool(t, 1)
	return db
}

// AppPool 另外開一個和 App 同樣角色的連線池。要測同時進行的請求時，連線要夠多，否則它們會排隊。
func (db *DB) AppPool(t *testing.T, maxConns int32) *pgxpool.Pool {
	t.Helper()
	return newPool(t, db.dsn, func(cfg *pgxpool.Config) {
		cfg.ConnConfig.User = "takotable_app"
		cfg.ConnConfig.Password = appPassword
		cfg.MaxConns = maxConns
	})
}

func newProvider(t *testing.T, dsn string) *goose.Provider {
	t.Helper()
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("開啟資料庫連線失敗：%v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	files, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatalf("讀取 migration 失敗：%v", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, files)
	if err != nil {
		t.Fatalf("建立 goose provider 失敗：%v", err)
	}
	return provider
}

func newPool(t *testing.T, dsn string, configure func(*pgxpool.Config)) *pgxpool.Pool {
	t.Helper()
	cfg, err := database.PoolConfig(dsn)
	if err != nil {
		t.Fatalf("解析連線字串失敗：%v", err)
	}
	if configure != nil {
		configure(cfg)
	}
	// 連線池要活到測試結束，清理時 t.Context() 已經取消，所以用獨立的 context。
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("建立連線池失敗：%v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
