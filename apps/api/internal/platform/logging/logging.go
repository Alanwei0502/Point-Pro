// Package logging 建立全專案共用的 slog logger，並提供 Gin 的請求 log middleware。
package logging

import (
	"log/slog"
	"os"
	"time"

	"github.com/gin-gonic/gin"
)

// New 建立 logger：正式環境輸出 JSON（方便日後送進 log 系統查詢），
// 本機開發輸出人類好讀的文字格式。
func New(json bool, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	if json {
		return slog.New(traceHandler{slog.NewJSONHandler(os.Stdout, opts)})
	}
	return slog.New(traceHandler{slog.NewTextHandler(os.Stdout, opts)})
}

// RequestLogger 每個 HTTP 請求結束後記一行 log：方法、路徑、狀態碼、耗時。
func RequestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		level := slog.LevelInfo
		if status >= 500 {
			level = slog.LevelError
		}
		// FullPath 是路由樣板（例如 /orders/:id），方便依 API 統計；
		// 沒有對應的路由時是空字串，改記實際請求的路徑。
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}
		logger.LogAttrs(c.Request.Context(), level, "http request",
			slog.String("method", c.Request.Method),
			slog.String("path", path),
			slog.Int("status", status),
			slog.Duration("duration", time.Since(start)),
		)
	}
}
