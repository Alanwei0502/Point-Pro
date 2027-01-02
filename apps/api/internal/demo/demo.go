// Package demo 建立公開示範網站用的「ABC熱炒」：60 天的營業紀錄，以及晚餐時間正在忙的門市。
//
// 資料都經過真正的 API 寫入，只有時間用 SQL 往前移，所以不會出現實際操作不出來的畫面。
// 這裡會直接改資料表，只能用在用完就丟的資料庫；API 的映像檔不包含這個 package。
package demo

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Alanwei0502/takotable/apps/api/internal/bill"
	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
	"github.com/Alanwei0502/takotable/apps/api/internal/devlinepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/devprinter"
	"github.com/Alanwei0502/takotable/apps/api/internal/devstripe"
	"github.com/Alanwei0502/takotable/apps/api/internal/httpserver"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/linepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/mailer"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/secretbox"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/stripe"
)

// Config 是建立示範需要的東西。
type Config struct {
	// Admin 是資料表擁有者，用來移動時間；App 是 API 用的角色。
	Admin, App *pgxpool.Pool
	// Zone 是門市的時區。挑一個現在剛好是晚餐時間的（見 DinnerZone）。
	Zone *time.Location
	// HistoryDays 是今天以前有幾天的營業紀錄。60 天才能看最近 30 天和前一段期間的比較。
	HistoryDays int
	// SiteURL 是後台與顧客頁面的網址，和網頁伺服器的設定相同。
	SiteURL url.URL
	Images  menu.Images
	// HTTP 用來下載餐點照片並上傳到 Images，nil 是不放照片。
	HTTP *http.Client
	Log  *slog.Logger
}

// Demo 是接好模擬服務的 API。
type Demo struct {
	Handler http.Handler

	cfg      Config
	idp      *devidp.Server
	linePay  *devlinepay.Server
	payments *bill.LinePay
	stripe   *devstripe.Server
	url      string
	servers  []*httptest.Server
	// printers 一直保持連線，畫面才不會說出單機斷線。
	printers []*devprinter.Printer
}

// dinner 是示範裡的「現在」大約幾點。
const dinner = 19

// DinnerZone 回傳現在剛好是晚餐時間的時區名稱。
//
// 示範的畫面要停在忙碌的晚餐時間，但資料庫與程式用的都是真的時鐘，所以改的是門市所在的時區。
// Etc/GMT 後面的正負號和一般的寫法相反：Etc/GMT-8 是 UTC+8。
func DinnerZone(now time.Time) string {
	offset := dinner - now.UTC().Hour()
	if offset < -12 {
		offset += 24
	}
	if offset > 14 {
		offset -= 24
	}
	return fmt.Sprintf("Etc/GMT%+d", -offset)
}

type discardMail struct{}

func (discardMail) Send(context.Context, mailer.Message) error { return nil }

// New 啟動 API 與它需要的模擬服務，用完要呼叫 Close。
func New(cfg Config) (*Demo, error) {
	gin.SetMode(gin.ReleaseMode)
	d := &Demo{cfg: cfg}
	serve := func(h http.Handler) string {
		srv := httptest.NewServer(h)
		d.servers = append(d.servers, srv)
		return srv.URL
	}

	// 網址要等伺服器啟動才知道，所以先放轉接的 handler。
	issuer := serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { d.idp.ServeHTTP(w, r) }))
	d.url = serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { d.Handler.ServeHTTP(w, r) }))

	var err error
	if d.idp, err = devidp.New(devidp.Config{Issuer: issuer, PublicURL: issuer, ClientID: "takotable"}); err != nil {
		return nil, fmt.Errorf("啟動登入服務失敗：%w", err)
	}
	d.linePay = devlinepay.New("http://line-pay.localhost")
	d.stripe = devstripe.New("http://stripe.localhost", d.url+"/webhooks/stripe")
	secrets, err := secretbox.New(base64.StdEncoding.EncodeToString(make([]byte, secretbox.KeySize)))
	if err != nil {
		return nil, fmt.Errorf("建立加密金鑰失敗：%w", err)
	}
	d.payments = bill.NewLinePay(cfg.App, linepay.New(serve(d.linePay)), secrets, cfg.SiteURL, cfg.Log)
	d.Handler, err = httpserver.NewRouter(httpserver.Deps{
		Logger: cfg.Log, Version: "demo", DB: cfg.App, Images: cfg.Images, Mailer: discardMail{}, SiteURL: cfg.SiteURL,
		Verifier: auth.NewVerifier(issuer, "takotable"),
		Live:     live.NewHub(),
		LinePay:  d.payments,
		Stripe: stripe.New(stripe.Config{
			BaseURL: serve(d.stripe), SecretKey: devstripe.SecretKey, WebhookSecret: devstripe.WebhookSecret, PriceID: devstripe.PriceID,
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("建立 router 失敗：%w", err)
	}
	return d, nil
}

// Close 停止模擬服務。
func (d *Demo) Close() {
	for _, srv := range d.servers {
		srv.CloseClientConnections()
		srv.Close()
	}
}

// Serve 在 l 提供 API 給網頁伺服器使用，直到 ctx 結束。
func (d *Demo) Serve(ctx context.Context, l net.Listener) error {
	srv := &http.Server{Handler: d.Handler, ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	go func() {
		for {
			if err := d.pollPrinters(ctx); err != nil && ctx.Err() == nil {
				d.cfg.Log.Warn("出單機連線失敗", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
			}
		}
	}()
	if err := srv.Serve(l); ctx.Err() == nil {
		return fmt.Errorf("API 停止了：%w", err)
	}
	return nil
}

// pollPrinters 讓每一台出單機把等著的單子印完。
func (d *Demo) pollPrinters(ctx context.Context) error {
	for _, p := range d.printers {
		for more := true; more; {
			var err error
			if more, err = p.Poll(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}
