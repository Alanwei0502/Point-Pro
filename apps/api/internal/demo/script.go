package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
	"github.com/Alanwei0502/takotable/apps/api/internal/devseed"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
)

// script 依序操作 API。任何一步失敗，後面的步驟都不執行，最後由 err 回報第一個錯誤，
// 所以每一步不用各自檢查，劇本讀起來才像劇本。
type script struct {
	*Demo
	ctx context.Context
	err error

	who    actor
	items  map[string]apigen.MenuItem
	names  map[uuid.UUID]string // 餐點的名稱，用來找套餐裡的選擇
	tables map[string]uuid.UUID
	guests int // 已經送出幾次的顧客，每次用不同的 IP 才不會被當成惡意佔位
}

// actor 是送出請求的人：登入後台的人、門市裝置上的店員，或什麼都沒有的顧客。
type actor struct {
	email            string
	device, operator string
}

const main = "/brands/" + devseed.Brand + "/locations/" + devseed.Location

// do 送出請求並解析回應。狀態碼不是 2xx 就記下錯誤。
func do[T any](s *script, method, target string, body any) (out T) {
	if s.err != nil {
		return out
	}
	raw, err := json.Marshal(body)
	if err != nil {
		s.err = fmt.Errorf("轉換 %s %s 的內容失敗：%w", method, target, err)
		return out
	}
	req := httptest.NewRequestWithContext(s.ctx, method, target, bytes.NewReader(raw))
	if body == nil {
		req = httptest.NewRequestWithContext(s.ctx, method, target, nil)
	} else {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case s.who.email != "":
		token, err := s.idp.AccessToken(devidp.User{Email: s.who.email})
		if err != nil {
			s.err = fmt.Errorf("簽發 token 失敗：%w", err)
			return out
		}
		req.Header.Set("Authorization", "Bearer "+token)
	case s.who.device != "":
		req.Header.Set(auth.DeviceHeader, s.who.device)
		if s.who.operator != "" {
			req.Header.Set(auth.OperatorHeader, s.who.operator)
		}
	default:
		s.guests++
		req.Header.Set("X-Real-IP", fmt.Sprintf("2001:db8:%x::1", s.guests))
	}
	rec := httptest.NewRecorder()
	s.Handler.ServeHTTP(rec, req)
	if rec.Code/100 != 2 {
		s.err = fmt.Errorf("%s %s 收到 %d：%s（送出 %s）", method, target, rec.Code, rec.Body, raw)
		return out
	}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			s.err = fmt.Errorf("解析 %s %s 的回應失敗：%w", method, target, err)
		}
	}
	return out
}

func (s *script) put(target string, body any)  { do[any](s, http.MethodPut, target, body) }
func (s *script) post(target string, body any) { do[any](s, http.MethodPost, target, body) }
func (s *script) create(target string, body any) uuid.UUID {
	return do[apigen.Created](s, http.MethodPost, target, body).Id
}

// sql 直接改資料表，用來移動時間。
func (s *script) sql(query string, args ...any) {
	if s.err != nil {
		return
	}
	if _, err := s.cfg.Admin.Exec(s.ctx, query, args...); err != nil {
		s.err = fmt.Errorf("執行 %q 失敗：%w", query, err)
	}
}

// as 換一個人操作，直到回傳的函式被呼叫。
func (s *script) as(who actor) (back func()) {
	before := s.who
	s.who = who
	return func() { s.who = before }
}

func (s *script) fail(format string, args ...any) {
	if s.err == nil {
		s.err = fmt.Errorf(format, args...)
	}
}

// dish 是點的一道餐點。選項與套餐的選擇用名稱指定；必選而沒有指定的，用第一個。
type dish struct {
	name    string
	n       int
	options []string
	note    string
	picks   []string // 套餐選的餐點
}

func d(name string, n int, options ...string) dish { return dish{name: name, n: n, options: options} }

func (x dish) with(note string) dish { x.note = note; return x }
func (x dish) pick(names ...string) dish {
	x.picks = names
	return x
}

// loadMenu 讀取目前的菜單，之後才能用名稱點餐。
func (s *script) loadMenu() {
	s.items, s.names = map[string]apigen.MenuItem{}, map[uuid.UUID]string{}
	for _, c := range do[apigen.Menu](s, http.MethodGet, "/brands/"+devseed.Brand+"/menu", nil).Categories {
		for _, i := range c.Items {
			s.items[i.Name], s.names[i.Id] = i, i.Name
		}
	}
}

func (s *script) item(name string) apigen.MenuItem {
	i, ok := s.items[name]
	if !ok {
		s.fail("菜單上沒有 %s", name)
	}
	return i
}

// options 選出指定的選項，並補上必選的第一個。
func choose(i apigen.MenuItem, wanted []string) (ids []uuid.UUID, price int) {
	ids = []uuid.UUID{}
	for _, g := range i.OptionGroups {
		picked := 0
		for _, o := range g.Options {
			for _, w := range wanted {
				if w == o.Name {
					ids, price, picked = append(ids, o.Id), price+o.PriceDelta, picked+1
				}
			}
		}
		for n := 0; picked < g.MinSelect; n, picked = n+1, picked+1 {
			ids, price = append(ids, g.Options[n].Id), price+g.Options[n].PriceDelta
		}
	}
	return ids, price
}

// lines 把餐點換成 API 的格式，並算出畫面上會顯示的總額。
func (s *script) lines(dishes []dish) (lines []apigen.OrderLineInput, total int) {
	for _, x := range dishes {
		i := s.item(x.name)
		options, extra := choose(i, x.options)
		line := apigen.OrderLineInput{ItemId: i.Id, Quantity: x.n, Note: x.note, OptionIds: options}
		picks := x.picks
		for _, g := range i.SetGroups {
			for range g.Count {
				if len(picks) == 0 {
					s.fail("%s 的 %s 選得不夠", x.name, g.Name)
					return nil, 0
				}
				found := false
				for _, c := range g.Choices {
					if s.names[c.ItemId] == picks[0] {
						ids, more := choose(s.item(picks[0]), nil)
						line.Picks = append(line.Picks, apigen.SetPick{ChoiceId: c.Id, OptionIds: ids})
						extra, found = extra+c.PriceDelta+more, true
						break
					}
				}
				if !found {
					s.fail("%s 的 %s 沒有 %s", x.name, g.Name, picks[0])
					return nil, 0
				}
				picks = picks[1:]
			}
		}
		lines, total = append(lines, line), total+(i.Price+extra)*x.n
	}
	return lines, total
}

// party 是一組來客。
type party struct {
	s      *script
	id     uuid.UUID
	path   string
	qr     string // 顧客點餐頁的 token
	seated time.Time
}

// seat 讓客人在 at 入座。
func (s *script) seat(at time.Time, size int, reservation *uuid.UUID, tables ...string) *party {
	p := &party{s: s, seated: at}
	in := apigen.SeatInput{PartySize: size, ReservationId: reservation}
	for _, t := range tables {
		id, ok := s.tables[t]
		if !ok {
			s.fail("沒有 %s 桌", t)
		}
		in.TableIds = append(in.TableIds, id)
	}
	p.id = s.create(main+"/visits", in)
	p.path = main + "/visits/" + p.id.String()
	s.sql(`UPDATE visits SET seated_at = $2 WHERE id = $1`, p.id, at)
	// 保留到預計離開的時間；店員看到的「還有多久」才會對。
	s.sql(`UPDATE table_holds SET period = tstzrange($2::timestamptz, $2::timestamptz + (upper(period) - lower(period))) WHERE visit_id = $1`, p.id, at)
	return p
}

// scan 產生點餐的 QR code，之後客人可以自己點餐。
func (p *party) scan() string {
	if p.qr == "" {
		p.qr = path.Base(do[apigen.OrderLink](p.s, http.MethodPost, p.path+"/order-link", nil).Url)
	}
	return p.qr
}

// order 由店員點餐，self 由客人用手機點餐。
func (p *party) order(at time.Time, dishes ...dish) *party {
	lines, total := p.s.lines(dishes)
	id := p.s.create(p.path+"/orders", apigen.OrderInput{RequestId: uuid.New(), ExpectedTotal: total, Items: lines})
	p.s.orderedAt(id, at)
	return p
}

func (p *party) self(at time.Time, dishes ...dish) *party {
	token := p.scan()
	lines, total := p.s.lines(dishes)
	defer p.s.as(actor{})()
	id := p.s.create("/visits/orders", apigen.GuestOrderInput{Token: token, RequestId: uuid.New(), ExpectedTotal: total, Items: lines})
	p.s.orderedAt(id, at)
	return p
}

func (s *script) orderedAt(id uuid.UUID, at time.Time) {
	s.sql(`UPDATE orders SET created_at = $2 WHERE id = $1`, id, at)
}

// call 讓客人用手機呼叫店員。
func (p *party) call(at time.Time, kind apigen.StaffCallKind) *party {
	token := p.scan()
	defer p.s.as(actor{})()
	p.s.post("/visits/call", apigen.StaffCallInput{Token: token, Kind: kind})
	p.s.sql(`UPDATE staff_calls SET called_at = $2 WHERE visit_id = $1 AND answered_at IS NULL`, p.id, at)
	return p
}

func (p *party) now() apigen.Visit { return do[apigen.Visit](p.s, http.MethodGet, p.path, nil) }

// serve 上菜。沒有指定餐點就全部上完。
func (p *party) serve(names ...string) *party {
	for _, o := range p.now().Orders {
		p.s.serve(o, names...)
	}
	return p
}

func (s *script) serve(o apigen.Order, names ...string) {
	wanted := func(name string) bool {
		for _, n := range names {
			if n == name {
				return true
			}
		}
		return len(names) == 0
	}
	target := main + "/order-items/"
	for _, i := range o.Items {
		for _, part := range i.Parts {
			if wanted(i.Name) || wanted(part.Name) {
				s.put(target+part.Id.String()+"/served", apigen.ServedInput{Version: part.Version, ServedQuantity: part.Quantity - i.CancelledQuantity*part.Quantity/i.Quantity})
			}
		}
		if len(i.Parts) == 0 && wanted(i.Name) {
			s.put(target+i.Id.String()+"/served", apigen.ServedInput{Version: i.Version, ServedQuantity: i.Quantity - i.CancelledQuantity})
		}
	}
}

// some 只先上 n 份。
func (p *party) some(name string, n int) *party {
	i := p.find(name)
	p.s.put(main+"/order-items/"+i.Id.String()+"/served", apigen.ServedInput{Version: i.Version, ServedQuantity: n})
	return p
}

func (p *party) cancel(name string, n int) *party {
	i := p.find(name)
	p.s.post(main+"/order-items/"+i.Id.String()+"/cancel", apigen.CancelInput{Version: i.Version, Quantity: n})
	return p
}

// find 找最後一次點的這道餐點。
func (p *party) find(name string) (found apigen.OrderItem) {
	for _, o := range p.now().Orders {
		for _, i := range o.Items {
			if i.Name == name {
				found = i
			}
		}
	}
	if found.Name == "" {
		p.s.fail("這一桌沒有點 %s", name)
	}
	return found
}

// pay 結帳整桌。method 是 cash、card，或自訂付款方式的 ID。
func (p *party) pay(at time.Time, method string) uuid.UUID {
	return p.s.checkout(p.path+"/checkout", p.now().Charges.Total, at, method)
}

func (s *script) checkout(target string, total int, at time.Time, method string) uuid.UUID {
	in := apigen.CheckoutInput{ExpectedTotal: total, Method: apigen.CheckoutInputMethod(method)}
	if custom, err := uuid.Parse(method); err == nil {
		in.Method, in.CustomMethodId = "other", &custom
	}
	id := s.create(target, in)
	s.paidAt(id, at)
	return id
}

func (s *script) paidAt(bill uuid.UUID, at time.Time) {
	s.sql(`UPDATE bills SET paid_at = $2, sold_at = $2 WHERE id = $1`, bill, at)
}

// linePay 讓客人自己用 LINE Pay 付清，回傳付款結果頁的 token。
func (p *party) linePay(at time.Time) string {
	token := p.scan()
	total := p.now().Charges.Total
	defer p.s.as(actor{})()
	paid := p.s.authorize("/visits/pay", apigen.GuestPayInput{Token: token, ExpectedTotal: total}, true)
	p.s.confirm(paid, apigen.Paid)
	p.s.sql(`UPDATE bills SET paid_at = $2, sold_at = $2 WHERE visit_id = $1 AND method = 'line_pay'`, p.id, at)
	return paid
}

// authorize 建立付款並由顧客在 LINE Pay 按下付款或取消，回傳付款結果頁的 token。
func (s *script) authorize(target string, in apigen.GuestPayInput, accept bool) string {
	id, err := strconv.ParseInt(path.Base(do[apigen.PaymentLink](s, http.MethodPost, target, in).Url), 10, 64)
	if err != nil {
		s.fail("LINE Pay 的付款網址不正確：%w", err)
		return ""
	}
	if accept {
		s.linePay.Authorize(id)
	} else {
		s.linePay.Cancel(id)
	}
	return path.Base(s.linePay.ConfirmURL(id))
}

func (s *script) confirm(token string, want apigen.LinePaymentStatus) {
	got := do[apigen.GuestPayment](s, http.MethodPost, "/payments/confirm", apigen.PaymentToken{Token: token})
	if got.Status != want {
		s.fail("LINE Pay 付款的結果是 %s，預期 %s", got.Status, want)
	}
}

// leave 讓客人在 at 離席。
func (p *party) leave(at time.Time) {
	p.s.post(p.path+"/end", nil)
	p.s.left(p, at)
}

func (s *script) left(p *party, at time.Time) {
	s.sql(`UPDATE visits SET left_at = $2 WHERE id = $1`, p.id, at)
	s.sql(`UPDATE table_holds SET period = tstzrange($2, $3) WHERE visit_id = $1`, p.id, p.seated, at)
}
