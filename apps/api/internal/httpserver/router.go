// Package httpserver 把各領域的 handler 組裝成一個 Gin router。
package httpserver

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/health"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/logging"
)

// handlers 把每個領域的 handler 嵌入（embed）進來，
// 讓它們的方法合起來滿足 oapi-codegen 產生的 StrictServerInterface。
// 之後新增領域（menu、reservation⋯）時，在這裡多嵌入一個 handler 即可。
type handlers struct {
	*health.Handler
}

// 編譯期檢查：如果 openapi.yaml 新增了 API 但還沒實作，這一行會編譯失敗。
var _ apigen.StrictServerInterface = handlers{}

// Deps 是建立 router 需要的依賴。
type Deps struct {
	Logger  *slog.Logger
	Version string
}

// NewRouter 建立掛好 middleware 與所有 API 的 Gin engine。
func NewRouter(deps Deps) *gin.Engine {
	r := gin.New()
	r.Use(logging.RequestLogger(deps.Logger), gin.Recovery())

	h := handlers{
		Handler: health.NewHandler(deps.Version),
	}
	apigen.RegisterHandlers(r, apigen.NewStrictHandler(h, nil))

	return r
}
