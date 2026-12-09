// Package db 存放資料庫的 migration 與 sqlc 查詢。
//
// migration 檔以 embed 編進執行檔，cmd/migrate 不必在執行時讀取原始碼目錄，
// 正式環境可以直接用映像檔裡的執行檔跑 migration。
package db

import "embed"

// Migrations 是 migrations/ 底下的 goose SQL 檔。
//
//go:embed migrations/*.sql
var Migrations embed.FS
