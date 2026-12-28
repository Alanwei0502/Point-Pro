package database

import "strings"

// QueryName 取出 sqlc 寫在查詢開頭的名稱（-- name: GetBrand :one），在 trace 裡比 SELECT 容易辨認。
// 不是 sqlc 產生的查詢（begin、commit）就用第一個字。
func QueryName(sql string) string {
	fields := strings.Fields(sql)
	switch {
	case len(fields) == 0:
		return "query"
	case len(fields) > 2 && fields[0] == "--" && fields[1] == "name:":
		return fields[2]
	default:
		return strings.ToUpper(fields[0])
	}
}
