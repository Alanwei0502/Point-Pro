// Package httpserver 把各領域的 handler 組裝成一個 Gin router。
package httpserver

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/account"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/brand"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/health"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/logging"
)

// 每個領域的型別都叫 Handler，直接嵌入會撞名，所以各取一個別名。
type (
	healthHandler  = health.Handler
	accountHandler = account.Handler
	brandHandler   = brand.Handler
)

// handlers 把每個領域的 handler 嵌入（embed）進來，
// 讓它們的方法合起來滿足 oapi-codegen 產生的 StrictServerInterface。
// 之後新增領域（menu、reservation⋯）時，在這裡多嵌入一個 handler 即可。
type handlers struct {
	*healthHandler
	*accountHandler
	*brandHandler
}

// 編譯期檢查：如果 openapi.yaml 新增了 API 但還沒實作，這一行會編譯失敗。
var _ apigen.StrictServerInterface = handlers{}

// Deps 是建立 router 需要的依賴。
type Deps struct {
	Logger   *slog.Logger
	Version  string
	DB       database.Beginner
	Verifier *auth.Verifier
}

// NewRouter 建立掛好 middleware 與所有 API 的 Gin engine。
func NewRouter(deps Deps) (*gin.Engine, error) {
	validate, err := validateRequest(deps.Verifier, deps.Logger)
	if err != nil {
		return nil, err
	}

	r := gin.New()
	// strict handler 把 *gin.Context 當成 context.Context 傳給領域程式。
	// 開啟後，取值與取消都會用請求本身的 context，才拿得到登入的人。
	r.ContextWithFallback = true
	r.Use(logging.RequestLogger(deps.Logger), gin.Recovery(), validate)

	h := handlers{
		healthHandler:  health.NewHandler(deps.Version),
		accountHandler: account.NewHandler(deps.DB),
		brandHandler:   brand.NewHandler(deps.DB),
	}
	writeError := func(c *gin.Context, err error) { apierr.Write(c, deps.Logger, err) }
	apigen.RegisterHandlers(r, apigen.NewStrictHandlerWithOptions(h, nil, apigen.StrictGinServerOptions{
		RequestErrorHandlerFunc:  writeError,
		HandlerErrorFunc:         writeError,
		ResponseErrorHandlerFunc: writeError,
	}))

	return r, nil
}
