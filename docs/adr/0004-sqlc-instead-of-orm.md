# 用 sqlc 手寫 SQL，不用 ORM

資料存取用 `pgx` 搭配 `sqlc`：手寫 SQL，由 `sqlc` 產生型別安全的 Go 程式碼；migration 用 `goose` 的純 SQL 檔，與 `sqlc` 共用 schema。這樣能真正練到 PostgreSQL 的 SQL 與查詢計畫，同時保有編譯期型別檢查。請不要把它「改善」成 GORM 之類的 ORM。

## Considered Options

- **GORM**：上手快，但隱藏 SQL，複雜查詢與效能問題難以掌握。
- **Query builder（squirrel / bun）**：介於兩者之間，但仍不如直接寫 SQL 清楚。
