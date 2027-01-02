package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// client 送出請求並記錄花費的時間。
type client struct {
	http  *http.Client
	stats *stats
	ip    string // 顧客的 IP，空的代表用真正的來源
}

// from 模擬從另一個 IP 連線：每家門市的客人共用店裡的網路，才測得到每個 IP 的次數限制。
// 和正式環境的 CloudFront 一樣放在 X-Forwarded-For，由 Caddy 讀取。
func (c *client) from(ip string) *client {
	other := *c
	other.ip = ip
	return &other
}

// credential 是一個帶憑證的 header，零值代表不用憑證。
type credential struct{ header, value string }

func newClient(site string) *client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &client{
		stats: newStats(),
		http: &http.Client{
			Transport: &http.Transport{
				// 每個品牌都有自己的子網域，全部連到同一個位址，不用設定 DNS。
				DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return dialer.DialContext(ctx, network, site)
				},
				MaxIdleConnsPerHost: 200,
			},
			// 頁面不應該轉址，轉址代表憑證失效，要算成失敗。
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

const requestTimeout = 30 * time.Second

// call 呼叫 API，失敗時回傳伺服器的錯誤內容。
func (c *client) call(ctx context.Context, as credential, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("轉成 JSON 失敗：%w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://app.localhost/api"+path, body)
	if err != nil {
		return fmt.Errorf("建立請求失敗：%w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if as.header != "" {
		req.Header.Set(as.header, as.value)
	}
	kind := kindWrite
	if method == http.MethodGet || path == "/visits/lookup" {
		kind = kindRead
	}
	status, answer, err := c.send(req, kind, "")
	if err != nil {
		return err
	}
	if status >= http.StatusBadRequest {
		return fmt.Errorf("%s %s 回傳 %d：%s", method, path, status, answer)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("讀取 %s 的回應失敗：%w", path, err)
	}
	return nil
}

// refresh 重新讀取網頁，和 router.refresh() 一樣只要 React 的資料，不要整份 HTML。
// 頁面是串流送出的，中途出錯也會是 HTTP 200，所以要確認內容裡有 want。
func (c *client) refresh(ctx context.Context, k kind, address, cookie, want string) (page string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"?_rsc", nil)
	if err != nil {
		c.stats.fail(k, err.Error())
		return ""
	}
	req.Header.Set("RSC", "1")
	req.Header.Set("Cookie", cookie)
	return c.sendWithin(req, k, want)
}

// version 查詢點餐頁目前的版本，失敗時是空字串（src/lib/changed.ts）。
func (c *client) version(ctx context.Context, page string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page+"/version", nil)
	if err != nil {
		c.stats.fail(kindVersion, err.Error())
		return ""
	}
	return c.sendWithin(req, kindVersion, ".")
}

// sendWithin 回傳回應的內容，失敗時是空字串。
func (c *client) sendWithin(req *http.Request, k kind, want string) string {
	ctx, cancel := context.WithTimeout(req.Context(), requestTimeout)
	defer cancel()
	status, body, err := c.send(req.WithContext(ctx), k, want)
	if err != nil || status != http.StatusOK {
		return ""
	}
	return string(body)
}

// open 開啟即時更新的連線，由呼叫的人關閉。
func (c *client) open(ctx context.Context, address, cookie string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("建立請求失敗：%w", err)
	}
	req.Header.Set("Cookie", cookie)
	res, err := c.do(req)
	if err != nil {
		return nil, fmt.Errorf("連線失敗：%w", err)
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("回傳 %d", res.StatusCode)
	}
	return res.Body, nil
}

func (c *client) do(req *http.Request) (*http.Response, error) {
	if c.ip != "" {
		req.Header.Set("X-Forwarded-For", c.ip)
	}
	return c.http.Do(req)
}

func (c *client) send(req *http.Request, k kind, want string) (status int, body []byte, err error) {
	start := time.Now()
	res, err := c.do(req)
	if err == nil {
		body, err = io.ReadAll(res.Body)
		_ = res.Body.Close()
		status = res.StatusCode
	}
	switch {
	case errors.Is(err, context.Canceled): // 測試結束時中斷的請求不算失敗
	case err != nil:
		c.stats.fail(k, "沒有回應")
	case status >= http.StatusMultipleChoices:
		c.stats.fail(k, fmt.Sprintf("HTTP %d", status))
	case !bytes.Contains(body, []byte(want)):
		c.stats.fail(k, "頁面內容不對")
	default:
		c.stats.add(k, time.Since(start))
	}
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s 失敗：%w", req.Method, req.URL.Path, err)
	}
	return status, body, nil
}

// signIn 走一次本機登入服務的流程，取得 access token。
func (c *client) signIn(ctx context.Context, idp, email string) (string, error) {
	const clientID, clientSecret, callback = "takotable", "local-only", "http://app.localhost/auth/callback"
	verifier := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	noRedirect := &http.Client{Timeout: requestTimeout, CheckRedirect: c.http.CheckRedirect}

	post := func(address string, form url.Values) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, fmt.Errorf("建立請求失敗：%w", err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return noRedirect.Do(req)
	}
	res, err := post(idp+"/oauth2/authorize?"+url.Values{
		"client_id": {clientID}, "redirect_uri": {callback}, "response_type": {"code"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}.Encode(), url.Values{"email": {email}})
	if err != nil {
		return "", err
	}
	_ = res.Body.Close()
	to, err := res.Location()
	if err != nil {
		return "", fmt.Errorf("登入服務回傳 %d：%w", res.StatusCode, err)
	}

	res, err = post(idp+"/oauth2/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {to.Query().Get("code")}, "redirect_uri": {callback},
		"code_verifier": {verifier}, "client_id": {clientID}, "client_secret": {clientSecret},
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&token); err != nil || token.AccessToken == "" {
		return "", fmt.Errorf("換不到 access token（HTTP %d）：%w", res.StatusCode, err)
	}
	return token.AccessToken, nil
}

// pick 從 0 到 n-1 選出 k 個不同的數字。
func pick(n, k int) []int { return mathrand.Perm(n)[:k] }
