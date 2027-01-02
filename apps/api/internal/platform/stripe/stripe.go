// Package stripe 呼叫 Stripe Billing，處理品牌的訂閱。
//
// 輸入信用卡、管理與取消訂閱都在 Stripe 的頁面上完成，我們不會碰到卡號。
// 文件：https://docs.stripe.com/billing/subscriptions/build-subscriptions
package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/telemetry"
)

// Version 固定 API 的版本，Stripe 改版時回應的格式才不會跟著變。
const Version = "2026-12-16.endive"

const timeout = 20 * time.Second

// Config 是 Stripe 帳戶的設定。
type Config struct {
	BaseURL       string // https://api.stripe.com，或本機的模擬服務
	SecretKey     string
	WebhookSecret string
	PriceID       string // 付費方案的價格
}

// Client 呼叫 Stripe。
type Client struct {
	cfg  Config
	http *http.Client
}

// New 建立 Client。
func New(cfg Config) *Client {
	cfg.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")
	return &Client{cfg: cfg, http: telemetry.HTTPClient(timeout)}
}

// Subscription 是客戶的一筆訂閱。
type Subscription struct {
	ID                string `json:"id"`
	Status            string `json:"status"`
	CancelAt          int64  `json:"cancel_at"`
	CancelAtPeriodEnd bool   `json:"cancel_at_period_end"`
	Items             struct {
		Data []struct {
			CurrentPeriodEnd int64 `json:"current_period_end"`
		} `json:"data"`
	} `json:"items"`
}

// PeriodEnd 是目前這一期結束的時間。
func (s Subscription) PeriodEnd() int64 {
	if len(s.Items.Data) == 0 {
		return 0
	}
	return s.Items.Data[0].CurrentPeriodEnd
}

// CreateCustomer 建立客戶。同一個 key 重複呼叫會得到同一個客戶。
func (c *Client) CreateCustomer(ctx context.Context, key, name string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	form := url.Values{"name": {name}, "metadata[brand_id]": {key}}
	if err := c.call(ctx, http.MethodPost, "/v1/customers", form, "customer-"+key, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("來自 Stripe 的回應缺少客戶編號")
	}
	return out.ID, nil
}

// CheckoutURL 建立訂閱的付款頁。
func (c *Client) CheckoutURL(ctx context.Context, customer, successURL, cancelURL string) (string, error) {
	return c.session(ctx, "/v1/checkout/sessions", url.Values{
		"mode": {"subscription"}, "customer": {customer},
		"line_items[0][price]": {c.cfg.PriceID}, "line_items[0][quantity]": {"1"},
		"success_url": {successURL}, "cancel_url": {cancelURL},
	})
}

// PortalURL 建立管理訂閱的頁面：換信用卡、看發票、取消。
func (c *Client) PortalURL(ctx context.Context, customer, returnURL string) (string, error) {
	return c.session(ctx, "/v1/billing_portal/sessions", url.Values{"customer": {customer}, "return_url": {returnURL}})
}

func (c *Client) session(ctx context.Context, path string, form url.Values) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	if err := c.call(ctx, http.MethodPost, path, form, "", &out); err != nil {
		return "", err
	}
	if out.URL == "" {
		return "", errors.New("來自 Stripe 的回應缺少網址")
	}
	return out.URL, nil
}

// Subscriptions 列出客戶的訂閱，包含已經結束的。
func (c *Client) Subscriptions(ctx context.Context, customer string) ([]Subscription, error) {
	var out struct {
		Data []Subscription `json:"data"`
	}
	query := url.Values{"customer": {customer}, "status": {"all"}, "limit": {"100"}}
	err := c.call(ctx, http.MethodGet, "/v1/subscriptions?"+query.Encode(), nil, "", &out)
	return out.Data, err
}

func (c *Client) call(ctx context.Context, method, path string, form url.Values, idempotencyKey string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("建立 Stripe 的請求失敗：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.SecretKey)
	req.Header.Set("Stripe-Version", Version)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("連線到 Stripe 失敗：%w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("讀取 Stripe 的回應失敗：%w", err)
	}
	if res.StatusCode != http.StatusOK {
		var failure struct {
			Error struct{ Type, Code, Message string }
		}
		_ = json.Unmarshal(raw, &failure)
		return fmt.Errorf("呼叫 Stripe 失敗，HTTP %d：%s %s %s", res.StatusCode, failure.Error.Type, failure.Error.Code, failure.Error.Message)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析 Stripe 的回應失敗：%w", err)
	}
	return nil
}

// Event 是 Stripe 的通知。只取出需要的欄位。
type Event struct {
	Type string `json:"type"`
	Data struct {
		Object struct {
			Customer string `json:"customer"`
		} `json:"object"`
	} `json:"data"`
}

// tolerance 是簽章時間和現在最多差多久，避免攔截到的舊通知被重送。
const tolerance = 5 * time.Minute

// ErrSignature 代表通知不是 Stripe 送的，或已經過期。
var ErrSignature = errors.New("來自 Stripe 的簽章不正確")

// ParseEvent 檢查簽章並解析通知。payload 要是收到的原始內容，一個 byte 都不能改。
func (c *Client) ParseEvent(payload []byte, header string, now time.Time) (Event, error) {
	var signedAt string
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		switch key, value, _ := strings.Cut(strings.TrimSpace(part), "="); key {
		case "t":
			signedAt = value
		case "v1": // 更換密鑰的期間會有兩個
			signatures = append(signatures, value)
		}
	}
	seconds, err := strconv.ParseInt(signedAt, 10, 64)
	if err != nil || now.Sub(time.Unix(seconds, 0)).Abs() > tolerance {
		return Event{}, ErrSignature
	}
	want := []byte(Sign(c.cfg.WebhookSecret, signedAt, payload))
	valid := false
	for _, s := range signatures {
		valid = valid || hmac.Equal(want, []byte(s))
	}
	if !valid {
		return Event{}, ErrSignature
	}
	// 其他種類的通知格式可能不同，只解析種類，需要時才讀客戶。
	var event Event
	if err := json.Unmarshal(payload, &event); err != nil {
		return Event{}, fmt.Errorf("解析 Stripe 的通知失敗：%w", err)
	}
	return event, nil
}

// Sign 計算通知的簽章：以 webhook 密鑰為金鑰的 HMAC-SHA256。
func Sign(secret, timestamp string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}
