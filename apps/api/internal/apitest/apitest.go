// Package apitest 啟動接上真的 PostgreSQL 與本機登入服務的完整 API，給各領域的整合測試使用。
package apitest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/bill"
	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
	"github.com/Alanwei0502/takotable/apps/api/internal/devlinepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/devstripe"
	"github.com/Alanwei0502/takotable/apps/api/internal/httpserver"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database/dbtest"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/linepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/mailer"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/objectstore"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/secretbox"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/stripe"
)

// API 是測試用的完整 API。
type API struct {
	// DB 在 WithoutDB 時是 nil。
	DB *dbtest.DB
	// Mail 收集 API 寄出的信。
	Mail *Mailbox
	// Images 記下被刪除的圖片。
	Images *ImageBucket
	// URL 是真的連得到的網址，給出單機這種自己送請求的對象使用。
	URL    string
	router *gin.Engine
	live   *live.Hub

	// LinePay 是模擬的 LINE Pay，用來代替顧客授權。Payments 用來直接執行背景的 Settle。
	LinePay  *devlinepay.Server
	Payments *bill.LinePay
	idp      *devidp.Server

	// Stripe 是模擬的 Stripe，用來代替客戶付款與改變訂閱。
	Stripe *devstripe.Server
}

// New 啟動 API 與一個新的資料庫。
func New(t *testing.T) *API {
	t.Helper()
	db := dbtest.New(t)
	// 正式環境也有很多條連線。只有一條的話，同時送出的請求會排隊，測不出有沒有上鎖。
	db.App = db.AppPool(t, 10)
	api := build(t, db.App)
	api.DB = db
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		api.live.Listen(ctx, db.App, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { stop(); <-done })
	return api
}

// WithoutDB 啟動沒有資料庫的 API，只能測不碰資料庫的部分，不需要 Docker。
func WithoutDB(t *testing.T) *API {
	t.Helper()
	return build(t, nil)
}

func build(t *testing.T, db database.Beginner) *API {
	t.Helper()
	gin.SetMode(gin.TestMode)

	// 登入服務的網址要等它啟動才知道，所以先放一個轉接的 handler。
	var idp *devidp.Server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { idp.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	idp, err := devidp.New(devidp.Config{Issuer: srv.URL, PublicURL: srv.URL, ClientID: "takotable"})
	if err != nil {
		t.Fatal(err)
	}

	fake := devlinepay.New("http://line-pay.test")
	fakeSrv := httptest.NewUnstartedServer(fake)
	fakeSrv.Config.ErrorLog = log.New(io.Discard, "", 0) // 模擬斷線時會有 panic 的紀錄
	fakeSrv.Start()
	t.Cleanup(fakeSrv.Close)
	secrets, err := secretbox.New(base64.StdEncoding.EncodeToString(make([]byte, secretbox.KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	siteURL := url.URL{Scheme: "http", Host: "takotable.test"}
	payments := bill.NewLinePay(db, linepay.New(fakeSrv.URL), secrets, siteURL, slog.New(slog.DiscardHandler))

	// Stripe 的通知要送回 API，但 API 還沒建立，同樣先放一個轉接的 handler。
	var router *gin.Engine
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { router.ServeHTTP(w, r) }))
	t.Cleanup(apiSrv.Close)
	fakeStripe := devstripe.New("http://stripe.test", apiSrv.URL+"/webhooks/stripe")
	stripeSrv := httptest.NewServer(fakeStripe)
	t.Cleanup(stripeSrv.Close)

	images := &ImageBucket{}
	imagesSrv := httptest.NewServer(images)
	t.Cleanup(imagesSrv.Close)

	mail, hub := &Mailbox{}, live.NewHub()
	router, err = httpserver.NewRouter(httpserver.Deps{
		// 500 的細節只寫在 log，測試失敗時要看得到；一般請求的 log 不輸出。
		Logger:   slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelError})),
		Version:  "test-version",
		DB:       db,
		Verifier: auth.NewVerifier(srv.URL, "takotable"),
		Images: objectstore.New(aws.Config{
			Region: "test", Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""),
		}, objectstore.Config{Bucket: "images", PublicURL: "http://images.test", InternalEndpoint: imagesSrv.URL}),
		Mailer:  mail,
		SiteURL: siteURL,
		Live:    hub,
		LinePay: payments,
		Stripe: stripe.New(stripe.Config{
			BaseURL: stripeSrv.URL, SecretKey: devstripe.SecretKey, WebhookSecret: devstripe.WebhookSecret, PriceID: devstripe.PriceID,
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &API{URL: apiSrv.URL, router: router, idp: idp, Mail: mail, Images: images, live: hub, LinePay: fake, Payments: payments, Stripe: fakeStripe}
}

// Serve 處理一個自己組成的請求，給不在契約裡的端點使用。
func (a *API) Serve(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

// Subscribe 讓品牌訂閱付費方案，admin 是品牌管理者的 email。回傳 Stripe 的客戶編號。
func (a *API) Subscribe(t *testing.T, brand, admin string) (customer string) {
	t.Helper()
	Want[apigen.StripePage](t, a, http.StatusCreated, Request{Method: "POST", Path: "/brands/" + brand + "/subscription/checkout", As: admin})
	err := a.DB.Admin.QueryRow(t.Context(),
		"SELECT s.customer_id FROM subscriptions s JOIN brands b ON b.id = s.brand_id WHERE b.slug = $1", brand).Scan(&customer)
	if err != nil {
		t.Fatal(err)
	}
	a.Stripe.Subscribe(customer)
	return customer
}

// AddTable 在門市的座位圖加一張桌子，location 是門市的路徑。
func (a *API) AddTable(t *testing.T, location, as, name string, capacity int) uuid.UUID {
	t.Helper()
	plan := Want[apigen.FloorPlan](t, a, http.StatusOK, Request{Method: "GET", Path: location + "/floor-plan", As: as})
	tables := Want[[]apigen.Table](t, a, http.StatusOK, Request{Method: "GET", Path: location + "/tables", As: as})
	id, n := uuid.New(), len(tables)
	tables = append(tables, apigen.Table{Id: id, Name: name, Capacity: capacity, OnlineBookable: true, Placement: apigen.TablePlacement{
		X: n % plan.Columns, Y: n / plan.Columns, Width: 1, Height: 1, Shape: apigen.ShapeRectangle,
	}})
	Want[any](t, a, http.StatusNoContent, Request{Method: "PUT", Path: location + "/floor-plan", As: as, Body: apigen.FloorPlanInput{
		Plan: plan, Tables: tables, RemovedTables: []uuid.UUID{},
	}})
	return id
}

// ImageBucket 代替 S3，記下被刪除的圖片。
type ImageBucket struct {
	mu      sync.Mutex
	deleted []string
}

func (b *ImageBucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.deleted = append(b.deleted, strings.TrimPrefix(r.URL.Path, "/images/"))
	w.WriteHeader(http.StatusNoContent)
}

// Deleted 列出到目前為止刪除的圖片。
func (b *ImageBucket) Deleted() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.deleted)
}

// Mailbox 代替真的寄信，把信留下來給測試檢查。
type Mailbox struct {
	mu   sync.Mutex
	sent []mailer.Message
	down bool
}

// Break 讓之後的信都寄不出去。
func (b *Mailbox) Break() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = true
}

// Send 記下這封信。
func (b *Mailbox) Send(_ context.Context, m mailer.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.down {
		return errors.New("mail server is down")
	}
	b.sent = append(b.sent, m)
	return nil
}

// Take 取出目前收到的信並清空。
func (b *Mailbox) Take() []mailer.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	sent := b.sent
	b.sent = nil
	return sent
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Logf("%s", bytes.TrimSpace(p))
	return len(p), nil
}

// Request 是一次 API 呼叫。
type Request struct {
	Method, Path string
	// As 是登入的人的 email；空字串代表沒有登入。
	As string
	// PlatformAdmin 讓登入的人屬於平台管理者群組。
	PlatformAdmin bool
	// Device、Operator 是門市裝置的憑證與操作憑證。
	Device, Operator string
	// ClientIP 是顧客的 IP，正式環境由 Caddy 填入。
	ClientIP string
	// Body 會轉成 JSON；nil 代表沒有內容。
	Body any
}

// Do 送出請求。
func (a *API) Do(t *testing.T, r Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, a.request(t, r))
	return rec
}

// Stream 送出請求，回傳還沒讀完的回應，用來測試長連線。用完要關閉 Body。
func (a *API) Stream(t *testing.T, r Request) *http.Response {
	t.Helper()
	srv := httptest.NewServer(a.router)
	t.Cleanup(srv.Close)
	req := a.request(t, r)
	target, err := url.Parse(srv.URL + r.Path)
	if err != nil {
		t.Fatal(err)
	}
	req.URL, req.RequestURI = target, ""
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (a *API) request(t *testing.T, r Request) *http.Request {
	t.Helper()
	var body io.Reader
	if r.Body != nil {
		raw, err := json.Marshal(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req := httptest.NewRequestWithContext(t.Context(), r.Method, r.Path, body)
	if r.Body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.As != "" {
		token, err := a.idp.AccessToken(devidp.User{Email: r.As, PlatformAdmin: r.PlatformAdmin})
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if r.Device != "" {
		req.Header.Set(auth.DeviceHeader, r.Device)
	}
	if r.Operator != "" {
		req.Header.Set(auth.OperatorHeader, r.Operator)
	}
	if r.ClientIP != "" {
		req.Header.Set("X-Real-IP", r.ClientIP)
	}
	return req
}

// Want 送出請求並確認狀態碼，回傳解析後的內容。沒有內容時回傳零值。
func Want[T any](t *testing.T, a *API, status int, r Request) T {
	t.Helper()
	rec := a.Do(t, r)
	if rec.Code != status {
		t.Fatalf("%s %s（%s）：預期 %d，收到 %d：%s", r.Method, r.Path, r.As, status, rec.Code, rec.Body)
	}
	var body T
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s %s：回應不是預期的 JSON：%v（%s）", r.Method, r.Path, err, rec.Body)
		}
	}
	return body
}

// WantError 確認請求以指定的狀態碼與錯誤代碼失敗。
func WantError(t *testing.T, a *API, status int, code string, r Request) {
	t.Helper()
	if got := Want[apigen.Error](t, a, status, r); got.Code != code {
		t.Errorf("%s %s（%s）：預期錯誤 %q，收到 %q", r.Method, r.Path, r.As, code, got.Code)
	}
}

// Together 讓所有請求真的重疊在一起，依原本的順序回傳狀態碼。
//
// 只是同時送出的話，幾乎每次都是一個做完另一個才開始，就算程式忘了上鎖也測不出來。
// 所以先鎖住 table 的所有資料，等每個請求都停下來等這個鎖，再一起放行。
func (a *API) Together(t *testing.T, table string, requests ...Request) []int {
	t.Helper()
	tx, err := a.DB.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "SELECT FROM "+pgx.Identifier{table}.Sanitize()+" FOR UPDATE"); err != nil {
		t.Fatal(err)
	}

	codes := make([]int, len(requests))
	done := make(chan int, len(requests))
	var wg sync.WaitGroup
	for i, r := range requests {
		wg.Go(func() {
			codes[i] = a.Do(t, r).Code
			done <- codes[i]
		})
	}
	a.waitUntilBlocked(t, len(requests), done)
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	return codes
}

// WaitUntilBlocked 等到請求停下來等鎖。請求沒有等待就完成，代表程式忘了上鎖。
func (a *API) WaitUntilBlocked(t *testing.T, done <-chan int) {
	t.Helper()
	a.waitUntilBlocked(t, 1, done)
}

func (a *API) waitUntilBlocked(t *testing.T, requests int, done <-chan int) {
	t.Helper()
	for range 200 {
		var blocked int
		err := a.DB.Admin.QueryRow(t.Context(),
			"SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked >= requests {
			return
		}
		select {
		case code := <-done:
			t.Fatalf("請求沒有等待鎖就完成了，收到 %d", code)
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Fatal("請求一直沒有完成，也沒有在等鎖")
}

// taipei 是測試的門市所在的時區。
var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

// Date 是 at 在門市當地的日期。不能直接用 at.Format：CI 的時區是 UTC，台北時間早上 8 點以前會變成前一天。
func Date(at time.Time) string { return at.In(taipei).Format(time.DateOnly) }
