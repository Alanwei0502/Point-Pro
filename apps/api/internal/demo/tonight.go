package demo

import (
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/devprinter"
	"github.com/Alanwei0502/takotable/apps/api/internal/devseed"
	"github.com/Alanwei0502/takotable/apps/api/internal/printer"
)

const shop = "/shops/" + devseed.Brand + "/locations/" + devseed.Location

// booking 是一筆訂位。status 是空字串代表還在等客人來。
type booking struct {
	name, note string
	size       int
	table      string
	status     apigen.ReservationStatus
}

// book 用店員代訂建立訂位。API 不能訂過去的時間，所以先訂在很久以後的空檔，再移過去。
func (t *story) book(at time.Time, b booking) uuid.UUID {
	t.guests++
	in := apigen.NewStaffReservation{
		RequestId: uuid.New(), StartsAt: at, PartySize: b.size, Name: b.name, Note: b.note,
		Phone: fmt.Sprintf("0900-000-%03d", t.guests%1000),
	}
	if b.table != "" {
		in.TableIds = &[]uuid.UUID{t.tables[b.table]}
	}
	past := !at.After(t.now)
	if past {
		in.StartsAt = t.on(29, 20, 0)
	}
	id := t.create(main+"/reservations", in)
	switch b.status {
	case apigen.Cancelled:
		t.post(main+"/reservations/"+id.String()+"/cancel", nil)
	case apigen.Seated, apigen.NoShow:
		t.sql(`DELETE FROM table_holds WHERE reservation_id = $1`, id)
		t.sql(`UPDATE reservations SET status = $2 WHERE id = $1`, id, string(b.status))
	}
	if past {
		t.sql(`UPDATE reservations SET starts_at = $2, ends_at = $2::timestamptz + (ends_at - starts_at), created_at = $2::timestamptz - interval '2 days' WHERE id = $1`, id, at)
		t.sql(`UPDATE table_holds SET period = tstzrange($2::timestamptz, $2::timestamptz + (upper(period) - lower(period))) WHERE reservation_id = $1`, id, at)
	}
	return id
}

// slot 是從現在算起第 n 個可以訂位的時段，每 30 分鐘一個。
func (t *story) slot(n int) time.Time {
	return t.now.Truncate(30 * time.Minute).Add(time.Duration(n+1) * 30 * time.Minute)
}

// bookings 是過去兩週與接下來幾天的訂位。
func (t *story) bookings() {
	t.who = t.mei
	notes := []string{"", "慶生，會帶蛋糕", "", "需要兒童座椅", "", "對海鮮過敏", "", "請安排安靜的位子", "公司聚餐，要開收據", "", "有長輩，請安排靠近門口", ""}
	status := []apigen.ReservationStatus{apigen.Seated, apigen.Seated, apigen.Seated, apigen.Cancelled, apigen.Seated, apigen.NoShow}
	for day := -14; day <= 7; day++ {
		if day == 0 {
			continue
		}
		for n := range 4 + t.rand.IntN(4) {
			b := booking{name: t.surname(), note: notes[t.rand.IntN(len(notes))], size: 2 + t.rand.IntN(7)}
			if day < 0 {
				b.status = status[t.rand.IntN(len(status))]
			} else if n == 3 {
				b.status = apigen.Cancelled
			}
			t.book(t.on(day, 17+n/2, 30*(1+n%2)), b)
		}
	}
	// 沒來的客人：姓名與電話查得到過去的紀錄
	t.backdate(t.on(-1, 23, 40))
}

// reserve 由顧客在網站上訂位，回傳查詢頁的 token。
func (t *story) reserve(at time.Time, size int, name, note string) string {
	defer t.as(actor{})()
	t.guests++
	return do[apigen.ReservationToken](t.script, http.MethodPost, shop+"/reservations", apigen.GuestReservationInput{
		RequestId: uuid.New(), StartsAt: at, PartySize: size, Name: name, Note: note, Locale: "zh-TW",
		Phone: fmt.Sprintf("0900-000-%03d", t.guests%1000), Email: fmt.Sprintf("guest%d@example.com", t.guests),
	}).Token
}

// tonight 是今天晚上：已經離開的客人、正在用餐的每一種狀況，以及接下來的訂位。
func (t *story) tonight() {
	s := t.script

	// ---- 已經離開的客人 ----
	s.who = t.hon
	a := s.seat(t.ago(88), 2, nil, "C4").order(t.ago(83), d("三杯雞", 1), d("炒高麗菜", 1), d("白飯", 2)).serve()
	ended := a.scan()
	a.pay(t.ago(32), "cash")
	a.leave(t.ago(30))

	b := s.seat(t.ago(87), 2, nil, "C5").order(t.ago(81), d("糖醋排骨", 1), d("蛤蠣湯", 1, "中"), d("蝦仁炒飯", 1)).serve()
	b.pay(t.ago(36), t.jko)
	b.leave(t.ago(33))

	// 六個人平均分成三份，付款方式各不相同
	split := s.seat(t.ago(86), 6, nil, "G2").order(t.ago(80), d("四人歡聚合菜", 1).pick(
		"宮保雞丁", "三杯中卷", "清蒸鱈魚", "炒空心菜", "蛤蠣湯", "白飯", "白飯", "白飯", "白飯"), d("鹽酥蝦", 1, "小辣"), d("可樂", 3)).serve()
	parts := 3
	s.put(split.path+"/split", apigen.SplitInput{ExpectedTotal: split.now().Charges.Total, Parts: &parts})
	for n, x := range split.now().Shares {
		s.checkout(split.path+"/split/"+x.Id.String()+"/checkout", x.Total, t.ago(24-n), []string{"cash", "card", t.jko}[n])
	}
	split.leave(t.ago(19))
	t.page("visit.splitDone", "app:/pos/visits/"+split.id.String())

	// 按錯付款方式：店長核准作廢，再重新結帳
	wrong := s.seat(t.ago(85), 2, nil, "C6").order(t.ago(78), d("沙茶炒牛肉", 1, "中辣"), d("炒水蓮菜", 1), d("白飯", 2)).serve()
	bill := wrong.pay(t.ago(29), "cash")
	s.post(main+"/bills/"+bill.String()+"/void", approval)
	s.sql(`UPDATE bills SET voided_at = $2 WHERE id = $1`, bill, t.ago(28))
	wrong.pay(t.ago(28), "card")
	wrong.leave(t.ago(26))

	// LINE Pay 付完才發現少算折扣：作廢後自動退款
	refund := s.seat(t.ago(84), 2, nil, "B6").order(t.ago(77), d("老皮嫩肉", 1), d("鳳梨蝦球", 1), d("蘋果汽水", 2)).serve()
	refunded := refund.linePay(t.ago(27))
	for _, x := range refund.bills() {
		s.post(main+"/bills/"+x.String()+"/void", approval)
		s.sql(`UPDATE bills SET voided_at = $2 WHERE id = $1`, x, t.ago(25))
	}
	if s.err == nil {
		s.err = s.payments.Settle(s.ctx, time.Now().Add(time.Hour))
	}
	s.put(refund.path+"/discount", apigen.DiscountChoice{DiscountId: &t.regular})
	refund.pay(t.ago(24), "cash")
	refund.leave(t.ago(22))
	t.page("pay.refunded", "shop:/pay/"+refunded)

	// 招待：折到 0 元，仍然留下帳單
	free := s.seat(t.ago(74), 1, nil, "C2").order(t.ago(70), d("肉絲炒飯", 1, "不辣"), d("薑絲鱸魚湯", 1, "小")).serve()
	s.put(free.path+"/discount", apigen.DiscountChoice{DiscountId: &t.treat})
	free.pay(t.ago(42), "cash")
	free.leave(t.ago(40))

	// 開店時網路不穩，先用紙本記帳，恢復後才補登
	late := s.seat(t.ago(73), 2, nil, "B2").order(t.ago(69), d("肉絲炒麵", 2, "小辣"), d("小菜毛豆", 1)).serve()
	in := apigen.CheckoutInput{ExpectedTotal: late.now().Charges.Total, Method: "cash", ReceivedAt: new(t.ago(45).Format("2006-01-02T15:04"))}
	s.sql(`UPDATE bills SET paid_at = $2 WHERE id = $1`, s.create(late.path+"/checkout", in), t.ago(15))
	late.leave(t.ago(14))

	t.takeaway()
	t.backdate(t.ago(40))

	// ---- 接下來的訂位 ----
	s.who = t.mei
	t.book(t.now.Truncate(30*time.Minute).Add(-30*time.Minute), booking{name: "趙先生", note: "靠窗", size: 2, table: "C1"}) // 遲到
	t.book(t.on(0, 18, 0), booking{name: "許小姐", size: 4, status: apigen.NoShow})
	t.book(t.on(0, 17, 30), booking{name: "鄭先生", size: 2, status: apigen.Cancelled, note: "臨時有事"})
	t.book(t.slot(0), booking{name: "楊小姐", note: "慶祝母親生日，會帶蛋糕", size: 2, table: "C2"})
	t.book(t.slot(0), booking{name: "公司聚餐 劉經理", note: "需要開收據，兩位吃素", size: 10, table: "G3"})
	t.book(t.slot(2), booking{name: "胡小姐", size: 2, table: "A1"}) // A1 的客人還在，座位圖會標出下一組
	t.book(t.slot(2), booking{name: "蔡先生", note: "需要兒童座椅", size: 5})
	guest := t.reserve(t.on(3, 18, 30), 4, "周雅文", "慶生，可以幫忙冰蛋糕嗎？")
	t.page("reservation.confirmed", "shop:/r/"+guest)
	gone := t.reserve(t.on(4, 19, 0), 3, "沈先生", "")
	func() {
		defer t.as(actor{})()
		s.post("/reservations/cancel", apigen.ReservationToken{Token: gone})
	}()
	t.page("reservation.cancelled", "shop:/r/"+gone)

	// ---- 正在用餐的客人。訂單依時間先後建立，待出餐的順序才對 ----
	s.who = t.mei
	company := t.book(t.on(0, 18, 0), booking{name: "王小姐", note: "公司聚餐", size: 8, table: "G1"})
	g1 := s.seat(t.ago(66), 8, &company, "G1")
	a5 := s.seat(t.ago(64), 4, nil, "A5", "A6")
	b1 := s.seat(t.ago(62), 2, nil, "B1")
	b3 := s.seat(t.ago(58), 2, nil, "B3")
	b4 := s.seat(t.ago(50), 2, nil, "B4")
	a4 := s.seat(t.ago(33), 2, nil, "A4")
	b5 := s.seat(t.ago(22), 2, nil, "B5")
	s.who = t.hon
	a3 := s.seat(t.ago(18), 2, nil, "A3")
	a2 := s.seat(t.ago(8), 2, nil, "A2")
	a1 := s.seat(t.ago(3), 2, nil, "A1")

	s.who = t.mei
	g1.order(t.ago(61), d("招牌海產鍋", 1, "大"), d("避風塘炒蟹", 2, "中辣"), d("三杯雞", 2, "小辣"), d("泰式檸檬鱸魚", 1), d("炒高麗菜", 2), d("白飯", 8), d("可樂", 4))
	a5.order(t.ago(58), d("蔥爆牛肉", 1), d("鐵板豆腐", 1, "小辣"), d("鹽酥龍珠", 1), d("炒空心菜", 1), d("白飯", 4), d("蘋果汽水", 2)).serve()
	b1.self(t.ago(56), d("宮保雞丁", 1, "中辣"), d("炒水蓮菜", 1), d("味噌鱸魚湯", 1, "小"), d("白飯", 2)).serve()
	b3.self(t.ago(52), d("三杯中卷", 1, "小辣"), d("蒼蠅頭", 1, "小辣"), d("白飯", 2)).serve()
	b4.order(t.ago(45), d("牛小排", 1), d("乾煸四季豆", 1), d("蝦仁炒飯", 1)).serve()
	g1.serve()
	counter := t.takeout(t.ago(27), "林先生", d("牛肉炒麵", 2, "小辣"), d("番茄豆腐蛋花湯", 1, "中"))
	t.serveOrder(counter)
	a4.order(t.ago(24), d("泰式檸檬蝦", 1, "大辣"), d("五更腸旺", 1, "中辣"), d("蛤蠣湯", 2, "小"), d("白飯", 2)).serve("白飯").some("蛤蠣湯", 1)
	t.page("online.ready", "shop:/t/"+t.online(t.ago(21), "何小姐", 1, d("三杯雞", 1), d("白飯", 2)).served(t))
	g1.order(t.ago(17), d("鹽酥蝦", 2, "中辣"), d("炒海瓜子", 1), d("牛小排", 2), d("酸梅湯", 3)).cancel("炒海瓜子", 1).some("酸梅湯", 3).some("牛小排", 1)
	b5.self(t.ago(15), d("雙人小酌套餐", 1).pick("三杯雞", "鹽酥龍珠", "炒水蓮菜", "可樂", "酸梅湯")).serve("可樂", "酸梅湯")
	a3.order(t.ago(12), d("糖醋里肌", 1).with("糖醋醬分開放"), d("鹹蛋炒苦瓜", 1), d("蚵仔湯", 1, "中"), d("白飯", 2)).serve("白飯")
	t.page("online.preparing", "shop:/t/"+t.online(t.ago(9), "孫先生", 2, d("宮保雞丁", 1, "小辣"), d("肉絲炒飯", 2, "不辣"), d("炒高麗菜", 1)).token)
	paid := t.takeout(t.ago(7), "周小姐", d("鳳梨蝦球", 1), d("炒空心菜", 1, "不加蔥"), d("白飯", 2))
	t.checkout(main+"/orders/"+paid.String()+"/checkout", t.takeoutOrder(paid).Charges.Total, t.ago(7), "card")
	b4.order(t.ago(6), d("柳橙汁", 2), d("酥炸絲瓜", 1))
	a2.self(t.ago(1), d("沙茶炒羊肉", 1, "小辣"), d("麻婆豆腐", 1, "不辣").with("小朋友要吃，不要花椒"), d("白飯", 2), d("蜂蜜檸檬", 1, "大（800ml）"))

	// 各付各的：有人先付了，其他人還沒
	shares := [][]apigen.ShareItem{{}, {}}
	for _, o := range a5.now().Orders {
		for n, i := range o.Items {
			switch i.Name {
			case "白飯", "蘋果汽水":
				shares[0] = append(shares[0], apigen.ShareItem{ItemId: i.Id, Quantity: i.Quantity / 2})
				shares[1] = append(shares[1], apigen.ShareItem{ItemId: i.Id, Quantity: i.Quantity / 2})
			default:
				shares[n%2] = append(shares[n%2], apigen.ShareItem{ItemId: i.Id, Quantity: i.Quantity})
			}
		}
	}
	s.put(a5.path+"/split", apigen.SplitInput{ExpectedTotal: a5.now().Charges.Total, Shares: &shares})
	for _, x := range a5.now().Shares {
		if x.Number == 1 {
			s.checkout(a5.path+"/split/"+x.Id.String()+"/checkout", x.Total, t.ago(4), "card")
		}
	}
	s.put(b4.path+"/discount", apigen.DiscountChoice{DiscountId: &t.regular})
	t.page("pay.paid", "shop:/pay/"+b3.linePay(t.ago(9)))
	b1.call(t.ago(3), apigen.Checkout)
	a3.call(t.ago(2), apigen.Help)
	// 付款到一半取消；換一桌按了付款卻斷線，結果還不知道
	func() {
		token, total := a4.scan(), a4.now().Charges.Total
		defer t.as(actor{})()
		t.page("pay.failed", "shop:/pay/"+t.authorize("/visits/pay", apigen.GuestPayInput{Token: token, ExpectedTotal: total}, false)+"?cancelled=1")
	}()

	for key, p := range map[string]*party{
		"visit.company": g1, "visit.split": a5, "visit.calling": b1, "visit.paid": b3, "visit.discount": b4,
		"visit.late": a4, "visit.set": b5, "visit.warning": a3, "visit.new": a2, "visit.empty": a1,
	} {
		t.page(key, "app:/pos/visits/"+p.id.String())
		t.page("guest."+key[len("visit."):], "shop:/o/"+p.scan())
	}
	t.page("guest.ended", "shop:/o/"+ended)
	t.page("order.staff", "app:/pos/visits/"+a1.id.String()+"/order")
	t.page("order.tables", "app:/pos/visits/"+a1.id.String()+"/tables")
	t.backdate(t.ago(12))
}

// bills 是這一桌還有效的帳單。
func (p *party) bills() (ids []uuid.UUID) {
	for _, b := range do[apigen.BillDay](p.s, http.MethodGet, main+"/bills", nil).Bills {
		if b.VisitId != nil && *b.VisitId == p.id && b.VoidedAt == nil {
			ids = append(ids, b.Id)
		}
	}
	return ids
}

// takeaway 是已經取走的外帶。
func (t *story) takeaway() {
	t.pastTakeout(t.ago(65))
	t.page("online.pickedUp", "shop:/t/"+t.online(t.ago(58), "謝小姐", -1, d("蝦仁炒飯", 1, "小辣"), d("蛤蠣湯", 1, "小")).served(t))
	for _, o := range do[apigen.PendingOrders](t.script, http.MethodGet, main+"/orders", nil).Orders {
		if o.Online != nil {
			t.post(main+"/orders/"+o.Id.String()+"/pickup", nil)
		}
	}
}

// online 是顧客在網站上點、已經用 LINE Pay 付清的外帶。
type online struct{ token string }

// online 讓顧客在 at 送出並付款，取餐時間是現在之後的第 quarters 個 15 分鐘，廚房從 at 開始做。
func (t *story) online(at time.Time, name string, quarters int, dishes ...dish) online {
	token := t.place(name, 0, dishes...)
	t.payOnline(token)
	pickup := t.now.Truncate(15 * time.Minute).Add(time.Duration(quarters) * 15 * time.Minute)
	t.sql(`UPDATE orders SET created_at = $2 WHERE id = (SELECT order_id FROM online_takeouts WHERE name = $1)`, name, at)
	t.sql(`UPDATE bills SET paid_at = $2, sold_at = $2 WHERE order_id = (SELECT order_id FROM online_takeouts WHERE name = $1)`, name, at)
	t.sql(`UPDATE online_takeouts SET created_at = $2, start_at = $2, pickup_at = $3 WHERE name = $1`, name, at, pickup)
	return online{token}
}

// served 把這位顧客的餐點全部做好。
func (o online) served(t *story) string {
	orders := do[apigen.PendingOrders](t.script, http.MethodGet, main+"/orders", nil).Orders
	for _, x := range orders {
		if x.Online != nil && x.CustomerName != nil {
			t.serve(x)
		}
	}
	return o.token
}

// place 送出線上外帶，選從最早算起第 n 個取餐時間，還沒付款。
func (t *story) place(name string, n int, dishes ...dish) string {
	lines, total := t.lines(dishes)
	defer t.as(actor{})()
	var open []time.Time
	for _, x := range do[apigen.TakeoutTimes](t.script, http.MethodGet, shop+"/takeout", nil).Times {
		if x.Available {
			open = append(open, x.At)
		}
	}
	if n >= len(open) {
		t.fail("線上外帶沒有第 %d 個取餐時間", n)
		return ""
	}
	t.guests++
	return do[apigen.TakeoutToken](t.script, http.MethodPost, shop+"/takeout-orders", apigen.OnlineTakeoutInput{
		RequestId: uuid.New(), PickupAt: open[n], Name: name, Phone: fmt.Sprintf("0900-000-%03d", t.guests%1000), ExpectedTotal: total, Items: lines,
	}).Token
}

func (t *story) payOnline(token string) (payment string) {
	defer t.as(actor{})()
	order := do[apigen.OnlineTakeout](t.script, http.MethodPost, "/takeouts/lookup", apigen.TakeoutToken{Token: token})
	payment = t.authorize("/takeouts/pay", apigen.GuestPayInput{Token: token, ExpectedTotal: order.Total}, true)
	t.confirm(payment, apigen.Paid)
	return payment
}

// takeouts 是線上外帶還沒開始做的每一種狀態。
func (t *story) takeouts() {
	later := t.place("蘇小姐", 4, d("四人歡聚合菜", 1).pick("蔥爆牛肉", "三杯中卷", "鹽酥蝦", "乾煸四季豆", "番茄豆腐蛋花湯", "白飯", "白飯", "白飯", "白飯"))
	t.payOnline(later)
	t.page("online.accepted", "shop:/t/"+later)

	t.page("online.unpaid", "shop:/t/"+t.place("高小姐", 2, d("三杯中卷", 1, "小辣"), d("白飯", 1)))
	old := t.place("羅先生", 3, d("炒高麗菜", 1), d("糖醋排骨", 1))
	t.sql(`UPDATE online_takeouts SET created_at = $1::timestamptz - interval '15 minutes', hold_until = $1 WHERE name = '羅先生'`, t.ago(6))
	t.page("online.expired", "shop:/t/"+old)

	// 扣款時連線中斷：不知道有沒有扣款，取餐時間先保留
	unknown := t.place("葉小姐", 1, d("沙茶炒牛肉", 1, "不辣"), d("白飯", 2))
	func() {
		defer t.as(actor{})()
		order := do[apigen.OnlineTakeout](t.script, http.MethodPost, "/takeouts/lookup", apigen.TakeoutToken{Token: unknown})
		payment := t.authorize("/takeouts/pay", apigen.GuestPayInput{Token: unknown, ExpectedTotal: order.Total}, true)
		t.linePay.DropRequests(10)
		t.confirm(payment, apigen.Confirming)
		t.linePay.DropRequests(0)
	}()
	t.page("online.paying", "shop:/t/"+unknown)

	// 廚房才發現沒有食材，店員取消並全額退款
	gone := t.place("馬先生", 2, d("清蒸鱈魚", 1, "不辣"), d("白飯", 2))
	t.payOnline(gone)
	t.who = t.mei
	for _, o := range do[apigen.PendingOrders](t.script, http.MethodGet, main+"/orders", nil).Orders {
		if o.CustomerName != nil && *o.CustomerName == "馬先生" {
			t.post(main+"/orders/"+o.Id.String()+"/cancel", apigen.TakeoutCancellation{Reason: "今天的鱈魚剛好賣完了，很抱歉。"})
		}
	}
	t.page("online.cancelled", "shop:/t/"+gone)

	t.who = owner
	for name, a := range map[string]apigen.Availability{"秋刀魚": apigen.SoldOut, "清蒸鱈魚": apigen.SoldOut, "蚵仔酥": apigen.SoldOut, "安格斯牛小排": apigen.Hidden} {
		t.put(main+"/availability/"+t.item(name).Id.String(), apigen.AvailabilityInput{Availability: a})
	}
	t.invite("蔡副店長", "", devseed.Location)
	t.printing()
	t.backdate(t.ago(5))
}

// printing 設定四台出單機：兩台正常，一台缺紙，一台斷線而由別台代印。
func (t *story) printing() {
	add := func(name string) (uuid.UUID, *devprinter.Printer) {
		address := do[apigen.PrinterAddress](t.script, http.MethodPost, main+"/printers", apigen.NewPrinter{Name: name}).Url
		for _, p := range do[[]apigen.Printer](t.script, http.MethodGet, main+"/printers", nil) {
			if p.Name == name {
				return p.Id, devprinter.New(t.url + strings.Replace(printer.Path, ":token", path.Base(address), 1))
			}
		}
		t.fail("找不到剛新增的出單機 %s（%s）", name, address)
		return uuid.Nil, nil
	}
	counter, counterPrinter := add("櫃檯")
	wok, wokPrinter := add("熱炒區")
	bar, barPrinter := add("飲料吧")
	grill, _ := add("炸烤區")
	if t.err != nil {
		return
	}
	barPrinter.SetStatus(devprinter.PaperOut)
	t.printers = []*devprinter.Printer{counterPrinter, wokPrinter, barPrinter}

	in := apigen.KitchenPrintersInput{}
	for _, x := range do[apigen.KitchenPrinters](t.script, http.MethodGet, main+"/kitchen-printers", nil).Stations {
		to := map[string]uuid.UUID{"熱炒區": wok, "炸烤區": grill, "湯品飲料區": bar}[x.Name]
		in.Printers = append(in.Printers, apigen.StationPrinter{StationId: &x.Id, PrinterId: to})
	}
	t.put(main+"/kitchen-printers", in)
	t.put(main+"/counter-printing", apigen.CounterPrinting{ReceiptPrinterId: &counter, QrPrinterId: &counter, PrintQrOnSeating: false})
	t.put(main+"/printers/"+grill.String(), apigen.PrinterInput{Name: "炸烤區", SubstituteId: &wok})
	t.sql(`UPDATE printers SET polled_at = $2 WHERE id = $1`, grill, t.ago(18))
}

// secondLocation 是剛開幕的第二家門市：沒有設定 LINE Pay，正在暫停顧客點餐。
func (t *story) secondLocation() {
	s := t.script
	s.who = owner
	var hours []apigen.OpeningHours
	for weekday := 1; weekday < 7; weekday++ { // 週日公休，平日有午休
		hours = append(hours, apigen.OpeningHours{Weekday: weekday, OpensAt: "11:30", ClosesAt: "14:30"}, apigen.OpeningHours{Weekday: weekday, OpensAt: "17:00", ClosesAt: "23:00"})
	}
	s.put(second+"/booking-rules", apigen.BookingRulesInput{SlotMinutes: 15, DiningMinutes: 90, BookingDays: 14, Hours: hours})
	plan := apigen.FloorPlanInput{RemovedTables: []uuid.UUID{}, Plan: apigen.FloorPlan{Columns: 12, Rows: 8, Fixtures: []apigen.FloorFixture{
		{Label: "廚房", X: 0, Y: 0, Width: 6, Height: 2}, {Label: "櫃檯", X: 8, Y: 0, Width: 4, Height: 2},
	}}}
	for n := range 6 {
		plan.Tables = append(plan.Tables, apigen.Table{Id: uuid.New(), Name: fmt.Sprintf("%d", n+1), Capacity: 4, OnlineBookable: true, Placement: apigen.TablePlacement{
			X: 1 + n%3*4, Y: 3 + n/3*3, Width: 2, Height: 2, Shape: apigen.ShapeRectangle,
		}})
	}
	s.put(second+"/floor-plan", plan)
	visit := s.create(second+"/visits", apigen.SeatInput{PartySize: 3, TableIds: []uuid.UUID{plan.Tables[1].Id}})
	link := do[apigen.OrderLink](s, http.MethodPost, second+"/visits/"+visit.String()+"/order-link", nil)
	s.put(second+"/ordering-pause", apigen.OrderingPauseInput{Minutes: 30})
	s.put(second+"/availability/"+s.item("招牌海產鍋").Id.String(), apigen.AvailabilityInput{Availability: apigen.Hidden})
	t.page("guest.paused", "shop:/o/"+path.Base(link.Url))
	t.backdate(t.on(-1, 15, 0))
}
