// Package devlinepay 是只在本機與測試使用的模擬 LINE Pay，實作 internal/platform/linepay 用到的 API。
//
// 它會檢查簽章，也能模擬回應遺失等狀況。行為依照官方文件，但不能代替在 sandbox 的實測。
package devlinepay

import (
	"crypto/hmac"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"strconv"
	"sync"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/linepay"
)

// 本機測試用的商家帳戶。
const (
	ChannelID     = "1234567890"
	ChannelSecret = "local-line-pay-secret"
)

type payment struct {
	ID                    int64
	Amount                int
	Name                  string
	ConfirmURL, CancelURL string
	state                 linepay.State
	refunded              bool
}

// Server 是模擬的 LINE Pay，資料只放在記憶體。
type Server struct {
	publicURL string
	mux       *http.ServeMux

	mu       sync.Mutex
	next     int64
	payments map[int64]*payment
	lose     int
	drop     int
}

// New 建立 Server。publicURL 是瀏覽器連得到的網址，用來組成付款頁的網址。
func New(publicURL string) *Server {
	// 真的交易編號是 19 位數，超過 JavaScript 能精確表示的整數，這裡也一樣。
	s := &Server{publicURL: publicURL, mux: http.NewServeMux(), next: 2026010100000000001, payments: map[int64]*payment{}}
	s.mux.HandleFunc("POST /v4/payments/request", s.signed(s.request))
	s.mux.HandleFunc("POST /v4/payments/{id}/confirm", s.signed(s.confirm))
	s.mux.HandleFunc("POST /v4/payments/{id}/refund", s.signed(s.refund))
	s.mux.HandleFunc("GET /v4/payments/requests/{id}/check", s.signed(s.check))
	s.mux.HandleFunc("GET /pay/{id}", s.page)
	s.mux.HandleFunc("POST /pay/{id}", s.decide)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// ConfirmURL 是顧客授權後會回到的網址。
func (s *Server) ConfirmURL(id int64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.payments[id].ConfirmURL
}

// Authorize 代替顧客在付款頁按下付款。
func (s *Server) Authorize(id int64) { s.set(id, linepay.Authorized) }

// Cancel 代替顧客取消付款。
func (s *Server) Cancel(id int64) { s.set(id, linepay.Closed) }

// LoseResponses 讓接下來 n 個 API 請求照常處理，但回應送不回去，模擬逾時或斷線。
func (s *Server) LoseResponses(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lose = n
}

// DropRequests 讓接下來 n 個 API 請求在處理之前就斷線。
func (s *Server) DropRequests(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drop = n
}

// Last 回傳最後一筆付款的編號，以及目前是否已扣款、已退款。
func (s *Server) Last() (id int64, completed, refunded bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = s.next - 1
	if p := s.payments[id]; p != nil {
		return id, p.state == linepay.Completed, p.refunded
	}
	return 0, false, false
}

func (s *Server) set(id int64, state linepay.State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.payments[id]; p != nil && p.state != linepay.Completed {
		p.state = state
	}
}

type reply struct {
	Code    string `json:"returnCode"`
	Message string `json:"returnMessage"`
	Info    any    `json:"info,omitempty"`
}

func (s *Server) signed(handle func(r *http.Request, body []byte) reply) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		want := linepay.Sign(ChannelSecret, r.URL.Path, string(body), r.Header.Get("X-LINE-Authorization-Nonce"))
		out := reply{Code: "1106", Message: "Header information error."}
		s.mu.Lock()
		if s.drop > 0 {
			s.drop--
			s.mu.Unlock()
			panic(http.ErrAbortHandler)
		}
		if r.Header.Get("X-LINE-ChannelId") == ChannelID && hmac.Equal([]byte(want), []byte(r.Header.Get("X-LINE-Authorization"))) {
			out = handle(r, body)
		}
		lost := s.lose > 0
		if lost {
			s.lose--
		}
		s.mu.Unlock()
		if lost {
			panic(http.ErrAbortHandler) // 直接切斷連線
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}

func (s *Server) request(_ *http.Request, body []byte) reply {
	var in struct {
		Amount   int `json:"amount"`
		Packages []struct {
			Products []struct {
				Name string `json:"name"`
			} `json:"products"`
		} `json:"packages"`
		RedirectURLs struct {
			ConfirmURL string `json:"confirmUrl"`
			CancelURL  string `json:"cancelUrl"`
		} `json:"redirectUrls"`
	}
	if err := json.Unmarshal(body, &in); err != nil || in.Amount <= 0 || len(in.Packages) == 0 || len(in.Packages[0].Products) == 0 {
		return reply{Code: "2101", Message: "Parameter error."}
	}
	id := s.next
	s.next++
	s.payments[id] = &payment{
		ID: id, Amount: in.Amount, Name: in.Packages[0].Products[0].Name,
		ConfirmURL: in.RedirectURLs.ConfirmURL, CancelURL: in.RedirectURLs.CancelURL,
	}
	return reply{Code: "0000", Message: "Success.", Info: map[string]any{
		"transactionId": id, "paymentUrl": map[string]string{"web": s.publicURL + "/pay/" + strconv.FormatInt(id, 10)},
	}}
}

func (s *Server) find(r *http.Request) *payment {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return s.payments[id]
}

func (s *Server) confirm(r *http.Request, body []byte) reply {
	var in struct {
		Amount int `json:"amount"`
	}
	p := s.find(r)
	switch err := json.Unmarshal(body, &in); {
	case err != nil || p == nil:
		return reply{Code: "1150", Message: "Transaction record not found."}
	case p.state == linepay.Completed:
		return reply{Code: "1198", Message: "Duplicate API request."}
	case p.state == linepay.Closed:
		return reply{Code: "1180", Message: "Payment time expired."}
	case p.state == linepay.Waiting:
		return reply{Code: "1169", Message: "Payment method selection and password authentication required."}
	case p.Amount != in.Amount:
		return reply{Code: "1124", Message: "Amount error."}
	}
	p.state = linepay.Completed
	return reply{Code: "0000", Message: "OK"}
}

func (s *Server) refund(r *http.Request, _ []byte) reply {
	switch p := s.find(r); {
	case p == nil || p.state != linepay.Completed:
		return reply{Code: "1150", Message: "Transaction record not found."}
	case p.refunded:
		return reply{Code: "1165", Message: "The transaction has already been refunded."}
	default:
		p.refunded = true
		return reply{Code: "0000", Message: "success"}
	}
}

func (s *Server) check(r *http.Request, _ []byte) reply {
	p := s.find(r)
	if p == nil {
		return reply{Code: "1150", Message: "Transaction record not found."}
	}
	return reply{Code: map[linepay.State]string{
		linepay.Waiting: "0000", linepay.Authorized: "0110", linepay.Completed: "0123", linepay.Closed: "0121",
	}[p.state], Message: "success"}
}

var page = template.Must(template.New("pay").Parse(`<!doctype html>
<html lang="zh-Hant"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>模擬 LINE Pay</title>
<style>body{font:16px system-ui;max-width:24rem;margin:4rem auto;padding:0 1rem}button{font:inherit;padding:.5rem 1rem}</style>
<h1>模擬 LINE Pay</h1>
<p>只在開發環境使用，不會真的付款。</p>
<p>{{.Name}}</p><p><strong>NT${{.Amount}}</strong></p>
<form method="post"><button name="decision" value="pay">付款</button> <button name="decision" value="cancel">取消</button></form>
</html>`))

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	p := s.find(r)
	s.mu.Unlock()
	if p == nil {
		http.NotFound(w, r)
		return
	}
	_ = page.Execute(w, p)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	p := s.find(r)
	s.mu.Unlock()
	if p == nil {
		http.NotFound(w, r)
		return
	}
	if r.PostFormValue("decision") == "pay" {
		s.Authorize(p.ID)
		http.Redirect(w, r, p.ConfirmURL, http.StatusSeeOther)
		return
	}
	s.Cancel(p.ID)
	http.Redirect(w, r, p.CancelURL, http.StatusSeeOther)
}
