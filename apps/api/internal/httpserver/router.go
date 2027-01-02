// Package httpserver 把各領域的 handler 組裝成一個 Gin router。
package httpserver

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/Alanwei0502/takotable/apps/api/internal/account"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/bill"
	"github.com/Alanwei0502/takotable/apps/api/internal/brand"
	"github.com/Alanwei0502/takotable/apps/api/internal/device"
	"github.com/Alanwei0502/takotable/apps/api/internal/export"
	"github.com/Alanwei0502/takotable/apps/api/internal/health"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/member"
	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
	"github.com/Alanwei0502/takotable/apps/api/internal/offline"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/logging"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/stripe"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/telemetry"
	"github.com/Alanwei0502/takotable/apps/api/internal/printer"
	"github.com/Alanwei0502/takotable/apps/api/internal/reservation"
	"github.com/Alanwei0502/takotable/apps/api/internal/shop"
	"github.com/Alanwei0502/takotable/apps/api/internal/subscription"
	"github.com/Alanwei0502/takotable/apps/api/internal/takeout"
	"github.com/Alanwei0502/takotable/apps/api/internal/visit"
	"github.com/Alanwei0502/takotable/apps/api/internal/waitlist"
)

// 每個領域的型別都叫 Handler，直接嵌入會撞名，所以各取一個別名。
type (
	healthHandler       = health.Handler
	accountHandler      = account.Handler
	brandHandler        = brand.Handler
	memberHandler       = member.Handler
	auditHandler        = audit.Handler
	menuHandler         = menu.Handler
	shopHandler         = shop.Handler
	reservationHandler  = reservation.Handler
	deviceHandler       = device.Handler
	waitlistHandler     = waitlist.Handler
	visitHandler        = visit.Handler
	orderHandler        = order.Handler
	offlineHandler      = offline.Handler
	takeoutHandler      = takeout.Handler
	billHandler         = bill.Handler
	liveHandler         = live.Handler
	subscriptionHandler = subscription.Handler
	printerHandler      = printer.Handler
	exportHandler       = export.Handler
)

// handlers 把每個領域的 handler 嵌入（embed）進來，
// 讓它們的方法合起來滿足 oapi-codegen 產生的 StrictServerInterface。
// 之後新增領域（menu、reservation⋯）時，在這裡多嵌入一個 handler 即可。
type handlers struct {
	*healthHandler
	*accountHandler
	*brandHandler
	*memberHandler
	*auditHandler
	*menuHandler
	*shopHandler
	*reservationHandler
	*deviceHandler
	*waitlistHandler
	*visitHandler
	*orderHandler
	*offlineHandler
	*takeoutHandler
	*billHandler
	*liveHandler
	*subscriptionHandler
	*printerHandler
	*exportHandler
}

// 編譯期檢查：如果 openapi.yaml 新增了 API 但還沒實作，這一行會編譯失敗。
var _ apigen.StrictServerInterface = handlers{}

// Deps 是建立 router 需要的依賴。
type Deps struct {
	Logger   *slog.Logger
	Version  string
	DB       database.Beginner
	Verifier *auth.Verifier
	Images   menu.Images
	Mailer   reservation.Mailer
	SiteURL  url.URL
	Live     *live.Hub
	LinePay  *bill.LinePay
	Stripe   *stripe.Client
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
	// 只相信 Caddy 填的標頭；預設會連使用者自己能偽造的 X-Forwarded-For 都相信。
	r.TrustedPlatform = clientIPHeader
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("設定信任的代理失敗：%w", err)
	}
	// 要放在最前面，後面的 log 才有 trace ID。
	// 即時更新是維持好幾個小時的連線，健康檢查與出單機每幾秒一次，記錄下來只會干擾判讀。
	// 出單機的網址裡還有憑證，不能出現在 trace 裡。
	r.Use(otelgin.Middleware(telemetry.Service, otelgin.WithGinFilter(func(c *gin.Context) bool {
		return c.FullPath() != "/healthz" && c.FullPath() != "/readyz" && !strings.HasSuffix(c.FullPath(), "/events") && c.FullPath() != printer.Path
	})))
	// 限流放在檢查格式之後，填錯欄位不算次數。
	r.Use(logging.RequestLogger(deps.Logger), gin.Recovery(), validate, limitPublic(deps.Logger), limitGuestBookings(deps.Logger))

	h := handlers{
		healthHandler:       health.NewHandler(deps.Version, deps.DB),
		accountHandler:      account.NewHandler(deps.DB),
		brandHandler:        brand.NewHandler(deps.DB),
		memberHandler:       member.NewHandler(deps.DB),
		auditHandler:        audit.NewHandler(deps.DB),
		menuHandler:         menu.NewHandler(deps.DB, deps.Images),
		shopHandler:         shop.NewHandler(deps.DB),
		reservationHandler:  reservation.NewHandler(deps.DB, deps.Mailer, deps.SiteURL),
		deviceHandler:       device.NewHandler(deps.DB),
		waitlistHandler:     waitlist.NewHandler(deps.DB),
		visitHandler:        visit.NewHandler(deps.DB, deps.Images, deps.SiteURL),
		orderHandler:        order.NewHandler(deps.DB),
		offlineHandler:      offline.NewHandler(deps.DB, deps.Images),
		takeoutHandler:      takeout.NewHandler(deps.DB),
		billHandler:         bill.NewHandler(deps.DB, deps.LinePay),
		liveHandler:         live.NewHandler(deps.DB, deps.Live),
		subscriptionHandler: subscription.NewHandler(deps.DB, deps.Stripe, deps.SiteURL, deps.Logger),
		printerHandler:      printer.NewHandler(deps.DB, deps.SiteURL, deps.Logger),
		exportHandler:       export.NewHandler(deps.DB, deps.Images, deps.Logger),
	}
	writeError := func(c *gin.Context, err error) { apierr.Write(c, deps.Logger, err) }
	strict := apigen.NewStrictHandlerWithOptions(h, []apigen.StrictMiddlewareFunc{ownContext}, apigen.StrictGinServerOptions{
		RequestErrorHandlerFunc:  writeError,
		HandlerErrorFunc:         writeError,
		ResponseErrorHandlerFunc: writeError,
	})
	apigen.RegisterHandlersWithOptions(r, strict, apigen.GinServerOptions{
		// 網址參數轉換失敗，例如 ID 不是 UUID。
		ErrorHandler: func(c *gin.Context, err error, _ int) {
			writeError(c, &apierr.Error{Status: http.StatusBadRequest, Code: "invalid_request", Message: err.Error()})
		},
	})

	// Stripe 呼叫的端點，格式由 Stripe 決定，而且要用原始內容驗證簽章，所以不放在契約裡。
	r.POST("/webhooks/stripe", h.Webhook)

	// 出單機連線的端點，格式由 Star 決定。
	r.POST(printer.Path, h.Poll)
	r.GET(printer.Path, h.Take)
	r.DELETE(printer.Path, h.Confirm)

	return r, nil
}

// ownContext 讓領域程式拿到自己的一份 context。
// Gin 會把 *gin.Context 回收給下一個請求，但逾時的計時器在回應之後可能還在用它，就會讀到別人的請求。
func ownContext(next apigen.StrictHandlerFunc, _ string) apigen.StrictHandlerFunc {
	return func(c *gin.Context, request any) (any, error) {
		return next(c.Copy(), request)
	}
}
