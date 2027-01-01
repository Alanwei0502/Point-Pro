// Package devprinter 是只在本機與測試使用的模擬出單機，依照 Star CloudPRNT 的順序詢問、取單與回報。
//
// 行為依照官方文件，但不能代替真機的實測（S13-4）。
package devprinter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
)

// 出單機在詢問時回報的狀態。
const (
	Ready     = "200 OK"
	PaperOut  = "410 Out of paper"
	CoverOpen = "420 Cover open"
)

// Page 是印出來的一張單子。
type Page struct {
	Token  string
	Image  []byte
	Header http.Header
}

// Printer 是一台模擬的出單機。
type Printer struct {
	// URL 是填進出單機的網址。
	URL string

	mu      sync.Mutex
	status  string
	printed []Page
	drawer  int
	silent  bool
	result  string
}

// New 建立一台連到 url 的出單機。
func New(url string) *Printer { return &Printer{URL: url, status: Ready} }

// SetStatus 模擬缺紙、上蓋開啟或恢復正常。
func (p *Printer) SetStatus(status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status = status
}

// Status 是目前的狀態。
func (p *Printer) Status() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

// LoseNextConfirmation 讓下一次印完之後的回報送不出去，模擬斷線。
func (p *Printer) LoseNextConfirmation() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.silent = true
}

// RejectNext 讓下一件工作印不出來，並回報這個結果，例如 "511 Media decoding error"。
func (p *Printer) RejectNext(result string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.result = result
}

// Printed 是印出來的單子，舊的在前。
func (p *Printer) Printed() []Page {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Page(nil), p.printed...)
}

// Drawer 是錢櫃打開過幾次。
func (p *Printer) Drawer() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.drawer
}

// Poll 詢問一次，有工作就取走、印出並回報。回傳有沒有工作。
func (p *Printer) Poll(ctx context.Context) (bool, error) {
	status := p.Status()
	// 官方文件規定 statusCode 要先編碼，因為同一個值也會放在網址裡。
	ask, err := json.Marshal(map[string]any{
		"status": "23 6 0 0 0 0 0 0 0 ", "printerMAC": "00:11:62:00:00:01", "statusCode": url.PathEscape(status), "printingInProgress": false,
	})
	if err != nil {
		return false, fmt.Errorf("轉換詢問的內容失敗：%w", err)
	}
	raw, _, err := p.send(ctx, http.MethodPost, nil, ask)
	if err != nil {
		return false, err
	}
	var job struct {
		JobReady   bool     `json:"jobReady"`
		MediaTypes []string `json:"mediaTypes"`
		JobToken   string   `json:"jobToken"`
	}
	if err := json.Unmarshal(raw, &job); err != nil {
		return false, fmt.Errorf("詢問的回應不是 JSON：%w", err)
	}
	// 缺紙時不取單，等恢復之後再來。
	if !job.JobReady || status != Ready {
		return false, nil
	}
	query := url.Values{"mac": {"00:11:62:00:00:01"}, "token": {job.JobToken}}
	query.Set("type", job.MediaTypes[0])
	image, header, err := p.send(ctx, http.MethodGet, query, nil)
	if err != nil {
		return false, err
	}

	p.mu.Lock()
	result, silent := p.result, p.silent
	p.result, p.silent = "", false
	if header.Get("X-Star-CashDrawer") == "start" {
		p.drawer++
	}
	if result == "" {
		result = Ready
		if header.Get("X-Star-Cut") != "none" { // 不切紙的只是為了開錢櫃
			p.printed = append(p.printed, Page{Token: job.JobToken, Image: image, Header: header})
		}
	}
	p.mu.Unlock()
	if silent {
		return true, nil
	}
	query.Del("type")
	query.Set("code", result)
	_, _, err = p.send(ctx, http.MethodDelete, query, nil)
	return true, err
}

func (p *Printer) send(ctx context.Context, method string, query url.Values, body []byte) ([]byte, http.Header, error) {
	target := p.URL
	if query != nil {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, nil, fmt.Errorf("出單機的網址不正確：%w", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("出單機連不到伺服器：%w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("讀取回應失敗：%w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("%s 收到 %d", method, res.StatusCode)
	}
	return raw, res.Header, nil
}
