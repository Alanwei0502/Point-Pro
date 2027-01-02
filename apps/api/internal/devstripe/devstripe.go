// Package devstripe 是只在本機與測試使用的模擬 Stripe，實作 internal/platform/stripe 用到的 API，
// 並且像真的 Stripe 一樣在訂閱變動時送出簽章過的通知。
//
// 行為依照官方文件，但不能代替在 Stripe 測試模式的實測。
package devstripe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/stripe"
)

// 本機測試用的設定值。
const (
	SecretKey     = "local-stripe-key"
	WebhookSecret = "local-stripe-webhook"
	PriceID       = "price_local_pro"
)

const period = 30 * 24 * time.Hour

type subscription struct {
	ID        string
	customer  string
	Status    string
	EndsAt    int64 // 取消後結束的時間，0 代表沒有取消
	PeriodEnd int64
}

type page struct {
	customer, successURL, returnURL string
	portal                          bool
}

// Server 是模擬的 Stripe，資料只放在記憶體。
type Server struct {
	publicURL, webhookURL string
	mux                   *http.ServeMux

	mu            sync.Mutex
	next          int
	customers     map[string]string // Idempotency-Key → 客戶編號
	pages         map[string]page
	subscriptions []*subscription
	held          [][]byte
	hold          bool
	afterList     func()
}

// New 建立 Server。publicURL 是瀏覽器連得到的網址，webhookURL 是接收通知的 API。
func New(publicURL, webhookURL string) *Server {
	s := &Server{
		publicURL: publicURL, webhookURL: webhookURL, mux: http.NewServeMux(),
		customers: map[string]string{}, pages: map[string]page{},
	}
	s.mux.HandleFunc("POST /v1/customers", s.authorized(s.createCustomer))
	s.mux.HandleFunc("POST /v1/checkout/sessions", s.authorized(s.createCheckout))
	s.mux.HandleFunc("POST /v1/billing_portal/sessions", s.authorized(s.createPortal))
	s.mux.HandleFunc("GET /v1/subscriptions", s.authorized(s.list))
	s.mux.HandleFunc("GET /pages/{id}", s.showPage)
	s.mux.HandleFunc("POST /pages/{id}", s.submitPage)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) authorized(handle http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+SecretKey {
			fail(w, http.StatusUnauthorized, "Invalid API Key provided")
			return
		}
		if r.Header.Get("Stripe-Version") != stripe.Version {
			fail(w, http.StatusBadRequest, "unexpected Stripe-Version")
			return
		}
		handle(w, r)
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"type": "invalid_request_error", "message": message}})
}

func (s *Server) id(prefix string) string {
	s.next++
	return prefix + "_local" + strconv.Itoa(s.next)
}

func (s *Server) createCustomer(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := r.Header.Get("Idempotency-Key")
	id, ok := s.customers[key]
	if !ok {
		id = s.id("cus")
		s.customers[key] = id
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"id": id})
}

func (s *Server) createCheckout(w http.ResponseWriter, r *http.Request) {
	if r.PostFormValue("mode") != "subscription" || r.PostFormValue("line_items[0][price]") != PriceID ||
		r.PostFormValue("line_items[0][quantity]") != "1" {
		fail(w, http.StatusBadRequest, "invalid line_items")
		return
	}
	s.createPage(w, page{
		customer: r.PostFormValue("customer"), successURL: r.PostFormValue("success_url"), returnURL: r.PostFormValue("cancel_url"),
	})
}

func (s *Server) createPortal(w http.ResponseWriter, r *http.Request) {
	s.createPage(w, page{customer: r.PostFormValue("customer"), returnURL: r.PostFormValue("return_url"), portal: true})
}

func (s *Server) createPage(w http.ResponseWriter, p page) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.known(p.customer) {
		fail(w, http.StatusBadRequest, "No such customer")
		return
	}
	id := s.id("session")
	s.pages[id] = p
	_ = json.NewEncoder(w).Encode(map[string]string{"url": s.publicURL + "/pages/" + id})
}

func (s *Server) known(customer string) bool {
	for _, id := range s.customers {
		if id == customer {
			return true
		}
	}
	return false
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	data := []map[string]any{}
	for _, sub := range s.subscriptions {
		if sub.customer != r.URL.Query().Get("customer") {
			continue
		}
		data = append(data, map[string]any{
			"id": sub.ID, "status": sub.Status, "cancel_at_period_end": sub.EndsAt != 0, "cancel_at": nil,
			"items": map[string]any{"data": []map[string]any{{"current_period_end": sub.PeriodEnd}}},
		})
	}
	after := s.afterList
	s.afterList = nil
	s.mu.Unlock()
	if after != nil {
		after()
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

// AfterNextList 在下一次查詢訂閱「已經讀出資料、還沒回應」的時候執行 fn，用來模擬回應比較慢的查詢。
func (s *Server) AfterNextList(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterList = fn
}

// HoldEvents 先把通知留著不送，直到 ReleaseEvents。
func (s *Server) HoldEvents() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hold = true
}

// ReleaseEvents 把留著的通知以相反的順序送出，每個送兩次：真的 Stripe 不保證順序，也可能重複。
func (s *Server) ReleaseEvents() {
	s.mu.Lock()
	held := s.held
	s.held, s.hold = nil, false
	s.mu.Unlock()
	slices.Reverse(held)
	for _, payload := range held {
		s.deliver(payload)
		s.deliver(payload)
	}
}

// Subscribe 代替客戶完成付款，成立一筆新的訂閱。
func (s *Server) Subscribe(customer string) {
	s.mu.Lock()
	s.subscriptions = append(s.subscriptions, &subscription{
		ID: s.id("sub"), customer: customer, Status: "active", PeriodEnd: time.Now().Add(period).Unix(),
	})
	s.mu.Unlock()
	s.notify("customer.subscription.created", customer)
}

// Set 改變客戶最後一筆訂閱的狀態。ending 代表已經取消，用到這一期結束。
func (s *Server) Set(customer, status string, ending bool) {
	s.mu.Lock()
	if sub := s.latest(customer); sub != nil {
		sub.Status, sub.EndsAt = status, 0
		if ending {
			sub.EndsAt = sub.PeriodEnd
		}
	}
	s.mu.Unlock()
	event := "customer.subscription.updated"
	if status == "canceled" {
		event = "customer.subscription.deleted"
	}
	s.notify(event, customer)
}

func (s *Server) latest(customer string) *subscription {
	var found *subscription
	for _, sub := range s.subscriptions {
		if sub.customer == customer {
			found = sub
		}
	}
	return found
}

func (s *Server) notify(event, customer string) {
	payload, _ := json.Marshal(map[string]any{
		"type": event, "data": map[string]any{"object": map[string]string{"customer": customer}},
	})
	s.mu.Lock()
	hold := s.hold
	if hold {
		s.held = append(s.held, payload)
	}
	s.mu.Unlock()
	if !hold {
		s.deliver(payload)
	}
}

func (s *Server) deliver(payload []byte) {
	now := strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.webhookURL, bytes.NewReader(payload))
	if err != nil {
		slog.Error("devstripe: webhook", "error", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", fmt.Sprintf("t=%s,v1=%s", now, stripe.Sign(WebhookSecret, now, payload)))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		slog.Error("devstripe: webhook", "error", err)
		return
	}
	_ = res.Body.Close()
	if res.StatusCode >= http.StatusMultipleChoices {
		slog.Error("devstripe: webhook rejected", "status", res.StatusCode)
	}
}

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="zh-Hant"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>模擬 Stripe</title>
<style>body{font:16px system-ui;max-width:28rem;margin:4rem auto;padding:0 1rem}button{font:inherit;padding:.5rem 1rem;margin:.25rem 0}</style>
<h1>模擬 Stripe</h1>
<p>只在開發環境使用，不會真的付款。</p>
<form method="post">
{{if .Portal}}
<p>訂閱狀態：<strong>{{with .Subscription}}{{.Status}}{{if .EndsAt}}（已取消，用到這一期結束）{{end}}{{else}}沒有訂閱{{end}}</strong></p>
<button name="do" value="cancel">取消訂閱（用到這一期結束）</button><br>
<button name="do" value="resume">恢復訂閱</button><br>
<button name="do" value="fail">模擬續訂扣款失敗</button><br>
<button name="do" value="end">模擬訂閱結束</button><br>
{{else}}
<button name="do" value="subscribe">訂閱</button>
{{end}}
<button name="do" value="back">返回</button>
</form>
</html>`))

func (s *Server) showPage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pages[r.PathValue("id")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_ = pageTemplate.Execute(w, map[string]any{"Portal": p.portal, "Subscription": s.latest(p.customer)})
}

func (s *Server) submitPage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	p, ok := s.pages[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	back := r.URL.Path
	switch r.PostFormValue("do") {
	case "subscribe":
		s.Subscribe(p.customer)
		back = p.successURL
	case "cancel":
		s.Set(p.customer, "active", true)
	case "resume":
		s.Set(p.customer, "active", false)
	case "fail":
		s.Set(p.customer, "past_due", false)
	case "end":
		s.Set(p.customer, "canceled", false)
	default:
		back = p.returnURL
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}
