// Package linepay 呼叫 LINE Pay Online API v4。
//
// 付款分兩段：Request 取得付款網址，顧客授權之後由我們呼叫 Confirm 才會扣款。
// 文件：https://developers-pay.line.me/online-api-v4
package linepay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/telemetry"
)

const currency = "TWD"

// Account 是商家帳戶的憑證。
type Account struct{ ChannelID, ChannelSecret string }

// Payment 是要請顧客付的一筆款項。
type Payment struct {
	OrderID string // 我們自己的編號，不能重複
	Amount  int
	Name    string // 顧客在 LINE Pay 看到的名稱
	// ConfirmURL、CancelURL 是授權或取消後顧客回來的網址。
	ConfirmURL, CancelURL string
}

// State 是一筆付款在 LINE Pay 的狀態。
type State int

// LINE Pay 的付款狀態。
const (
	Waiting    State = iota // 顧客還沒授權
	Authorized              // 已授權，可以 Confirm
	Completed               // 已扣款
	Closed                  // 顧客取消、逾時或失敗，沒有扣款
)

// Error 是 LINE Pay 回傳的錯誤。
type Error struct{ Code, Message string }

func (e *Error) Error() string { return "LINE Pay " + e.Code + "：" + e.Message }

const codeAlreadyRefunded = "1165"

// Client 呼叫 LINE Pay。
type Client struct {
	baseURL string
	http    *http.Client
}

// New 建立 Client。baseURL 是 https://api-pay.line.me、sandbox，或本機的模擬服務。
func New(baseURL string) *Client {
	return &Client{baseURL: strings.TrimSuffix(baseURL, "/"), http: telemetry.HTTPClient(0)}
}

// Request 建立付款，回傳 LINE Pay 的交易編號與給顧客的付款網址。
func (c *Client) Request(ctx context.Context, a Account, p Payment) (transactionID int64, paymentURL string, err error) {
	type product struct {
		Name     string `json:"name"`
		Quantity int    `json:"quantity"`
		Price    int    `json:"price"`
	}
	type pack struct {
		ID       string    `json:"id"`
		Amount   int       `json:"amount"`
		Products []product `json:"products"`
	}
	body := map[string]any{
		"amount": p.Amount, "currency": currency, "orderId": p.OrderID,
		"packages":     []pack{{ID: "1", Amount: p.Amount, Products: []product{{Name: p.Name, Quantity: 1, Price: p.Amount}}}},
		"redirectUrls": map[string]string{"confirmUrl": p.ConfirmURL, "cancelUrl": p.CancelURL},
	}
	var info struct {
		TransactionID int64 `json:"transactionId"`
		PaymentURL    struct {
			Web string `json:"web"`
		} `json:"paymentUrl"`
	}
	if err := c.call(ctx, a, 15*time.Second, http.MethodPost, "/v4/payments/request", body, &info); err != nil {
		return 0, "", err
	}
	if info.TransactionID == 0 || info.PaymentURL.Web == "" {
		return 0, "", fmt.Errorf("LINE Pay 的回應缺少交易編號或付款網址")
	}
	return info.TransactionID, info.PaymentURL.Web, nil
}

// ConfirmTimeout 是 Confirm 最久等多久。文件要求至少 40 秒。
const ConfirmTimeout = 45 * time.Second

// Confirm 扣款。回傳錯誤時不代表沒有扣款（可能只是逾時），要用 Check 確認。
func (c *Client) Confirm(ctx context.Context, a Account, transactionID int64, amount int) error {
	path := fmt.Sprintf("/v4/payments/%d/confirm", transactionID)
	return c.call(ctx, a, ConfirmTimeout, http.MethodPost, path, map[string]any{"amount": amount, "currency": currency}, nil)
}

// Check 查詢付款的狀態。
func (c *Client) Check(ctx context.Context, a Account, transactionID int64) (State, error) {
	path := fmt.Sprintf("/v4/payments/requests/%d/check", transactionID)
	code, _, err := c.send(ctx, a, 25*time.Second, http.MethodGet, path, nil)
	if err != nil {
		return 0, err
	}
	switch code.Code {
	case "0000":
		return Waiting, nil
	case "0110":
		return Authorized, nil
	case "0123":
		return Completed, nil
	case "0121", "0122":
		return Closed, nil
	}
	return 0, &code
}

// Refund 全額退款。已經退過也算成功，所以可以重試。
func (c *Client) Refund(ctx context.Context, a Account, transactionID int64) error {
	path := fmt.Sprintf("/v4/payments/%d/refund", transactionID)
	code, _, err := c.send(ctx, a, 25*time.Second, http.MethodPost, path, map[string]any{})
	if err != nil {
		return err
	}
	if code.Code != "0000" && code.Code != codeAlreadyRefunded {
		return &code
	}
	return nil
}

func (c *Client) call(ctx context.Context, a Account, timeout time.Duration, method, path string, in, info any) error {
	code, raw, err := c.send(ctx, a, timeout, method, path, in)
	if err != nil {
		return err
	}
	if code.Code != "0000" {
		return &code
	}
	if info == nil {
		return nil
	}
	if err := json.Unmarshal(raw, info); err != nil {
		return fmt.Errorf("解析 LINE Pay 的回應失敗：%w", err)
	}
	return nil
}

// send 送出請求。LINE Pay 不管成功或失敗都回 HTTP 200，結果看 returnCode。
func (c *Client) send(ctx context.Context, a Account, timeout time.Duration, method, path string, in any) (Error, json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return Error{}, nil, fmt.Errorf("轉換 LINE Pay 的請求失敗：%w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return Error{}, nil, fmt.Errorf("建立 LINE Pay 的請求失敗：%w", err)
	}
	nonce := uuid.NewString()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-LINE-ChannelId", a.ChannelID)
	req.Header.Set("X-LINE-Authorization-Nonce", nonce)
	// 簽的內容要和送出去的 body 一個 byte 都不差。GET 沒有 body 也沒有用到 query string。
	req.Header.Set("X-LINE-Authorization", Sign(a.ChannelSecret, path, string(body), nonce))

	res, err := c.http.Do(req)
	if err != nil {
		return Error{}, nil, fmt.Errorf("連線到 LINE Pay 失敗：%w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Error{}, nil, fmt.Errorf("讀取 LINE Pay 的回應失敗：%w", err)
	}
	var out struct {
		ReturnCode    string          `json:"returnCode"`
		ReturnMessage string          `json:"returnMessage"`
		Info          json.RawMessage `json:"info"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ReturnCode == "" {
		return Error{}, nil, fmt.Errorf("LINE Pay 的回應不正確：HTTP %d", res.StatusCode)
	}
	return Error{Code: out.ReturnCode, Message: out.ReturnMessage}, out.Info, nil
}

// Sign 計算請求的簽章：以 channel secret 為金鑰的 HMAC-SHA256。
// payload 是 POST 的 body，或 GET 的 query string（不含問號）。
func Sign(secret, path, payload, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(secret + path + payload + nonce))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
