package demo

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
	"github.com/Alanwei0502/takotable/apps/api/internal/devlinepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/devseed"
)

// Manifest 是輸出畫面時需要的東西：登入用的憑證，以及每個情境在哪一頁。
type Manifest struct {
	Token    string    `json:"token"`
	Device   string    `json:"device"`
	Operator string    `json:"operator"`
	Now      time.Time `json:"now"`
	// Pages 的內容是「網站:路徑」，網站是 app（後台與門市裝置）或 shop（顧客頁面）。
	Pages map[string]string `json:"pages"`
}

const (
	brandPath = "/brands/" + devseed.Brand
	second    = brandPath + "/locations/zuoying" // 第二家門市，用來對照還沒設定好的樣子

	setupDays = 75 // 幾天前開始使用系統
)

// Seed 建立全部的資料，需要一個套用過 migration 的空資料庫。
func (d *Demo) Seed(ctx context.Context) (Manifest, error) {
	s := &script{Demo: d, ctx: ctx, tables: map[string]uuid.UUID{}}
	t := &story{script: s, now: time.Now().In(d.cfg.Zone).Truncate(time.Minute), pages: map[string]string{}, rand: rand.New(rand.NewPCG(1, 2))} //nolint:gosec // 每次都要產生一樣的資料
	// 從營業開始的時間推算，避免剛好跨到打烊或隔天。
	if h := t.now.Hour(); h < dinner || h > dinner+1 {
		return Manifest{}, fmt.Errorf("門市現在是 %s，要用晚餐時間的時區", t.now.Format("15:04"))
	}
	s.sql("ALTER TABLE locations ALTER COLUMN timezone SET DEFAULT '" + d.cfg.Zone.String() + "'")
	if s.err != nil {
		return Manifest{}, s.err
	}
	seeder := devseed.Seeder{
		DB: d.cfg.App, Images: d.cfg.Images, HTTP: d.cfg.HTTP, Log: d.cfg.Log, Now: time.Now,
		AdminSubject: devidp.User{Email: devidp.DemoAdmin}.Subject(), SkipReservations: true,
	}
	var noPhoto int
	// 沒有設定 HTTP 就不放照片。
	// 照片在外部網站，偶爾會有幾張抓不到。再執行一次會補上；還是沒有就不要發布缺照片的示範。
	for range 3 {
		if err := seeder.Run(ctx); err != nil {
			return Manifest{}, fmt.Errorf("建立ABC熱炒失敗：%w", err)
		}
		if err := d.cfg.Admin.QueryRow(ctx, "SELECT count(*) FROM menu_items WHERE image_key IS NULL").Scan(&noPhoto); err != nil {
			return Manifest{}, fmt.Errorf("檢查照片失敗：%w", err)
		}
		if noPhoto == 0 || d.cfg.HTTP == nil {
			noPhoto = 0
			break
		}
	}
	if noPhoto > 0 {
		return Manifest{}, fmt.Errorf("有 %d 項餐點的照片抓不到", noPhoto)
	}

	t.setup()
	t.history()
	t.bookings()
	t.tonight()
	t.takeouts()
	t.secondLocation()
	if s.err == nil {
		s.err = d.pollPrinters(ctx)
	}
	token, err := d.idp.AccessToken(devidp.User{Email: devidp.DemoAdmin})
	if s.err == nil && err != nil {
		s.err = fmt.Errorf("簽發 token 失敗：%w", err)
	}
	return Manifest{Token: token, Device: t.device, Operator: t.boss.operator, Now: t.now, Pages: t.pages}, s.err
}

// story 是整個劇本共用的狀態。
type story struct {
	*script
	now   time.Time
	rand  *rand.Rand
	pages map[string]string

	device         string
	boss, mei, hon actor // 在門市裝置上操作的人：老闆與兩位店員
	jko            string
	regular, treat uuid.UUID // 熟客與招待的折扣
}

var owner = actor{email: devidp.DemoAdmin}

// ago 是幾分鐘前。
func (t *story) ago(minutes int) time.Time { return t.now.Add(-time.Duration(minutes) * time.Minute) }

// on 是幾天前（負的）或幾天後的某個時間。
func (t *story) on(day, hour, minute int) time.Time {
	y, m, d := t.now.Date()
	return time.Date(y, m, d+day, hour, minute, 0, 0, t.cfg.Zone)
}

// backdate 把到目前為止還沒移動過的操作紀錄移到 at，維持原本的順序。
func (t *story) backdate(at time.Time) {
	t.sql(`UPDATE audit_logs a SET created_at = $1::timestamptz + n.n * interval '47 seconds'
		FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM audit_logs WHERE created_at > $2) n WHERE a.id = n.id`, at, t.now.Add(-10*time.Second))
}

// setup 是開店前在後台做好的設定。
func (t *story) setup() {
	s := t.script
	s.who = owner
	s.sql(`UPDATE members SET display_name = CASE employee_number WHEN '1' THEN '陳老闆' WHEN '101' THEN '小美' ELSE '阿宏' END`)

	// 方案與第二家門市。免費方案只能有一家。
	do[apigen.StripePage](s, http.MethodPost, brandPath+"/subscription/checkout", nil)
	var customer string
	if s.err == nil {
		s.err = s.cfg.Admin.QueryRow(s.ctx, "SELECT customer_id FROM subscriptions").Scan(&customer)
	}
	if s.err == nil {
		s.stripe.Subscribe(customer)
	}
	do[apigen.Location](s, http.MethodPost, brandPath+"/locations", apigen.Location{Slug: "zuoying", Name: "左營門市"})

	// 出餐區、常用的選項群組、套餐
	s.loadMenu()
	station := map[string]uuid.UUID{}
	for _, name := range []string{"熱炒區", "炸烤區", "湯品飲料區"} {
		station[name] = s.create(brandPath+"/stations", apigen.StationInput{Name: name})
	}
	menu := do[apigen.Menu](s, http.MethodGet, brandPath+"/menu", nil)
	var order []uuid.UUID
	for _, c := range menu.Categories {
		at := station["熱炒區"]
		switch {
		case strings.Contains(c.Name, "炸") || strings.Contains(c.Name, "烤"):
			at = station["炸烤區"]
		case strings.Contains(c.Name, "湯") || strings.Contains(c.Name, "飲料") || strings.Contains(c.Name, "火鍋"):
			at = station["湯品飲料區"]
		}
		s.put(brandPath+"/menu/categories/"+c.Id.String(), apigen.CategoryInput{Name: c.Name, StationId: &at})
		order = append(order, c.Id)
	}
	for _, g := range []apigen.OptionGroupPresetInput{
		{Name: "辣度", MinSelect: 1, MaxSelect: 1, Options: []apigen.PresetOption{{Name: "不辣"}, {Name: "小辣"}, {Name: "中辣"}, {Name: "大辣"}}},
		{Name: "加量", MinSelect: 0, MaxSelect: 1, Options: []apigen.PresetOption{{Name: "加量10元", PriceDelta: 10}, {Name: "加量20元", PriceDelta: 20}}},
		{Name: "冰塊", MinSelect: 1, MaxSelect: 1, Options: []apigen.PresetOption{{Name: "正常冰"}, {Name: "少冰"}, {Name: "去冰"}}},
	} {
		s.create(brandPath+"/menu/option-group-presets", g)
	}
	sets := s.create(brandPath+"/menu/categories", apigen.CategoryInput{Name: "合菜套餐"})
	group := func(name string, count int, choices ...any) apigen.MenuSetGroupInput {
		g := apigen.MenuSetGroupInput{Name: name, Count: count}
		for n := 0; n < len(choices); n += 2 {
			g.Choices = append(g.Choices, apigen.MenuSetChoiceInput{ItemId: s.item(choices[n].(string)).Id, PriceDelta: choices[n+1].(int)})
		}
		return g
	}
	pair := apigen.MenuItemInput{
		CategoryId: sets, Name: "雙人小酌套餐", Description: "兩道主菜、一份青菜，再配兩瓶飲料", Price: 560, OptionGroups: []apigen.MenuOptionGroupInput{},
		SetGroups: []apigen.MenuSetGroupInput{
			group("主菜", 2, "宮保雞丁", 0, "糖醋排骨", 0, "三杯雞", 30, "鹽酥龍珠", 20, "避風塘炒蟹", 220),
			group("青菜", 1, "炒高麗菜", 0, "炒空心菜", 0, "炒水蓮菜", 40),
			group("飲料", 2, "可樂", 0, "蘋果汽水", 0, "日式綠茶", 10, "酸梅湯", 40),
		},
	}
	pairID := s.create(brandPath+"/menu/items", pair)
	s.create(brandPath+"/menu/items", apigen.MenuItemInput{
		CategoryId: sets, Name: "四人歡聚合菜", Description: "三道主菜、一份青菜、一鍋湯，附四碗白飯", Price: 1380, OptionGroups: []apigen.MenuOptionGroupInput{},
		SetGroups: []apigen.MenuSetGroupInput{
			group("主菜", 3, "宮保雞丁", 0, "蔥爆牛肉", 0, "三杯中卷", 30, "清蒸鱈魚", 50, "鹽酥蝦", 30, "蔥燒炒蟹", 180),
			group("青菜", 1, "炒高麗菜", 0, "炒空心菜", 0, "乾煸四季豆", 30),
			group("湯品", 1, "蛤蠣湯", 0, "味噌鱸魚湯", 0, "番茄豆腐蛋花湯", 0),
			group("白飯", 4, "白飯", 0),
		},
	})
	s.sql(`UPDATE menu_items i SET image_key = p.image_key FROM menu_items p
		WHERE (i.name, p.name) IN (('雙人小酌套餐', '三杯雞'), ('四人歡聚合菜', '招牌海產鍋'))`)
	s.put(brandPath+"/menu/order", apigen.MenuOrder{Ids: append([]uuid.UUID{sets}, order...)})
	s.loadMenu()

	// 中山旗艦店的設定
	s.put(main+"/service-charge", apigen.ServiceCharge{Percent: 10})
	s.put(main+"/line-pay", apigen.LinePayInput{ChannelId: devlinepay.ChannelID, ChannelSecret: devlinepay.ChannelSecret})
	s.put(main+"/takeout", apigen.TakeoutSetting{Enabled: true, LeadMinutes: 30, PerTime: 3})
	s.put(main+"/staff-calls", apigen.StaffCallSetting{Enabled: true})
	s.put(main+"/cash-float", apigen.CashFloat{Amount: 5000})
	t.jko = s.create(main+"/payment-methods", apigen.CustomPaymentMethodInput{Name: "街口支付"}).String()
	s.create(main+"/payment-methods", apigen.CustomPaymentMethodInput{Name: "全支付"})
	percent, hundred, all := 10, 100, 100000
	t.regular = s.create(main+"/discounts", apigen.DiscountInput{Name: "熟客九折", Percent: &percent})
	s.create(main+"/discounts", apigen.DiscountInput{Name: "打卡折 100 元", Amount: &hundred})
	t.treat = s.create(main+"/discounts", apigen.DiscountInput{Name: "招待", Amount: &all})
	expired := s.create(main+"/discounts", apigen.DiscountInput{Name: "開幕八折", Percent: new(20)})

	// 人員：加上三位店員，其中一位離職；店長用邀請連結加入
	for _, p := range []apigen.NewStaff{
		{DisplayName: "阿志", EmployeeNumber: "103", Pin: "582914"},
		{DisplayName: "雅婷", EmployeeNumber: "104", Pin: "731628"},
		{DisplayName: "小凱", EmployeeNumber: "105", Pin: "904275"},
	} {
		s.create(main+"/staff", p)
	}
	t.invite("林店長", "manager.lin@example.com", devseed.Location)
	t.invite("吳店長", "manager.wu@example.com", "zuoying")
	t.backdate(t.on(-setupDays, 15, 0))
	do[any](s, http.MethodDelete, main+"/discounts/"+expired.String(), nil)
	for _, p := range do[[]apigen.Staff](s, http.MethodGet, main+"/staff", nil) {
		switch p.DisplayName {
		case "小凱":
			do[any](s, http.MethodDelete, main+"/staff/"+p.Id.String(), nil)
		case "雅婷": // 忘記 PIN，由老闆重設
			s.put(main+"/staff/"+p.Id.String(), apigen.StaffInput{DisplayName: p.DisplayName, EmployeeNumber: p.EmployeeNumber, Pin: new("640382")})
		}
	}
	t.backdate(t.on(-20, 14, 30))
	pair.Price = 590 // 漲價，操作紀錄看得到原本的價格
	s.put(brandPath+"/menu/items/"+pairID.String(), pair)
	s.loadMenu()
	t.backdate(t.on(-1, 15, 20))

	// 門市裝置
	t.device = t.bind("櫃檯平板")
	t.bind("廚房平板")
	t.bind("外場手持機")
	lost := t.bind("舊的手持機")
	for _, x := range do[apigen.ListDevices200JSONResponse](s, http.MethodGet, main+"/devices", nil) {
		if x.Name == "舊的手持機" && lost != "" {
			do[any](s, http.MethodDelete, main+"/devices/"+x.Id.String(), nil)
		}
	}
	t.backdate(t.on(-setupDays+1, 15, 0))
	s.sql(`UPDATE devices SET created_at = $1`, t.on(-setupDays+1, 15, 0))
	t.boss = t.operate(devseed.Staff[0].Number, devseed.Staff[0].PIN)
	t.hon = t.operate(devseed.Staff[2].Number, devseed.Staff[2].PIN)
	t.mei = t.operate(devseed.Staff[1].Number, devseed.Staff[1].PIN)

	for _, x := range do[[]apigen.Table](s, http.MethodGet, main+"/tables", nil) {
		s.tables[x.Name] = x.Id
	}
	t.page("menu.set", "app:/abc/menu/"+s.item("四人歡聚合菜").Id.String())
	t.page("menu.options", "app:/abc/menu/"+s.item("宮保雞丁").Id.String())
	t.page("menu.sizes", "app:/abc/menu/"+s.item("蛤蠣湯").Id.String())
}

func (t *story) page(key, target string) { t.pages[key] = target }

// invite 邀請店長，email 是空字串時還沒接受。
func (t *story) invite(name, email, location string) string {
	token := do[apigen.InvitationToken](t.script, http.MethodPost, brandPath+"/invitations", apigen.NewInvitation{
		Role: "manager", DisplayName: name, Locations: []string{location},
	}).Token
	if email != "" {
		defer t.as(actor{email: email})()
		t.post("/invitations/accept", apigen.InvitationTokenInput{Token: token})
	}
	return token
}

func (t *story) bind(name string) string {
	return do[apigen.DeviceCredential](t.script, http.MethodPost, main+"/devices", apigen.DeviceInput{Name: name}).Token
}

// operate 在另一台裝置輸入 PIN。同一台裝置換人之後，前一位的憑證就失效，所以每個人各用一台。
func (t *story) operate(number, pin string) actor {
	device := t.device
	if number != devseed.Staff[0].Number {
		device = t.bind("手持機 " + number)
	}
	defer t.as(actor{device: device})()
	return actor{device: device, operator: do[apigen.DeviceCredential](t.script, http.MethodPost, "/device/operator", apigen.PinCredential{EmployeeNumber: number, Pin: pin}).Token}
}

var approval = apigen.PinCredential{EmployeeNumber: devseed.Staff[0].Number, Pin: devseed.Staff[0].PIN}

// popular 是客人常點的菜。越前面越常點，總覽的熱銷餐點才有高低。
var popular = []string{
	"白飯", "三杯雞", "宮保雞丁", "炒高麗菜", "可樂", "蒼蠅頭", "鹽酥蝦", "沙茶炒牛肉", "蛤蠣湯", "糖醋排骨", "老皮嫩肉",
	"炒水蓮菜", "蔥爆牛肉", "五更腸旺", "鐵板豆腐", "鳳梨蝦球", "酸梅湯", "肉絲炒飯", "三杯中卷", "麻婆豆腐", "烤日式鯖魚",
	"炒海瓜子", "客家小炒", "蘋果汽水", "鹽酥龍珠", "蝦仁炒飯", "乾煸四季豆", "泰式檸檬鱸魚", "招牌海產鍋", "避風塘炒蟹", "牛小排",
}

func (t *story) some(n int) []dish {
	picked := map[string]bool{}
	var dishes []dish
	for len(dishes) < n {
		x := t.rand.Float64()
		name := popular[int(x*x*float64(len(popular)))]
		if !picked[name] {
			picked[name] = true
			dishes = append(dishes, d(name, 1+t.rand.IntN(2)*t.rand.IntN(2)))
		}
	}
	return dishes
}

// history 是今天以前每天的生意：入座、點餐、結帳與打烊清點。
func (t *story) history() {
	s := t.script
	// 開始營業的前一晚先把零用金放進錢櫃。
	s.who = t.mei
	previous := t.closeDay(-t.cfg.HistoryDays-1, nil)
	for day := -t.cfg.HistoryDays; day < 0; day++ {
		if s.err != nil {
			return
		}
		date := t.on(day, 0, 0)
		parties := 7 + t.rand.IntN(4)
		switch date.Weekday() {
		case time.Friday, time.Saturday:
			parties += 6
		case time.Sunday:
			parties += 3
		case time.Monday: // 每兩週公休一次，總覽上會是 $0
			if _, week := date.ISOWeek(); week%2 == 0 {
				parties = 0
			}
		}
		names := [...]string{"A1", "A2", "A3", "A4", "A5", "A6", "B1", "B2", "B3", "B4", "B5", "B6", "C1", "C2", "C3", "C4", "C5", "C6"}
		for n := range parties {
			s.who = []actor{t.mei, t.hon}[n%2]
			at := t.on(day, 17, 35+n*13)
			size, table := 1+t.rand.IntN(2), names[n%len(names)]
			if n%6 == 5 {
				size, table = 6+t.rand.IntN(4), fmt.Sprintf("G%d", 1+n/6%3)
			}
			if n%5 == 3 {
				t.pastTakeout(at)
				continue
			}
			p := s.seat(at, size, nil, table)
			p.order(at.Add(6*time.Minute), t.some(2+size/2+t.rand.IntN(3))...)
			if n == 2 && day%9 == 0 {
				s.put(p.path+"/discount", apigen.DiscountChoice{DiscountId: &t.regular})
			}
			out := at.Add(time.Duration(55+t.rand.IntN(40)) * time.Minute)
			if day == -3 && n == 4 { // 沒付錢就走了，核准之後直接離席
				s.post(p.path+"/leave-unpaid", approval)
				s.left(p, out)
				continue
			}
			switch k := t.rand.IntN(10); {
			case k < 4:
				p.pay(out, "cash")
			case k < 7:
				p.pay(out, "card")
			case k < 9:
				p.linePay(out)
			default:
				p.pay(out, t.jko)
			}
			p.leave(out.Add(4 * time.Minute))
		}
		if parties == 0 {
			continue
		}
		previous = t.closeDay(day, previous)
		t.backdate(t.on(day, 23, 10))
	}
	// 前天有人打電話訂了外帶，做好了卻一直沒來拿
	s.who = t.hon
	id := t.takeout(t.on(-2, 20, 5), "高先生", d("牛肉炒飯", 2, "小辣"), d("蛤蠣湯", 1, "中"))
	t.serveOrder(id)
}

// pastTakeout 是已經付清並取走的櫃檯外帶。
func (t *story) pastTakeout(at time.Time) {
	id := t.takeout(at, t.surname(), t.some(2)...)
	o := t.takeoutOrder(id)
	t.serve(o)
	t.checkout(main+"/orders/"+id.String()+"/checkout", o.Charges.Total, at.Add(time.Minute), []string{"cash", "card"}[t.rand.IntN(2)])
}

func (t *story) takeout(at time.Time, name string, dishes ...dish) uuid.UUID {
	lines, total := t.lines(dishes)
	id := t.create(main+"/orders", apigen.TakeoutOrderInput{CustomerName: name, RequestId: uuid.New(), ExpectedTotal: total, Items: lines})
	t.orderedAt(id, at)
	return id
}

// takeoutOrder 從待出餐清單找到這張訂單。
func (t *story) takeoutOrder(id uuid.UUID) apigen.Order {
	for _, o := range do[apigen.PendingOrders](t.script, http.MethodGet, main+"/orders", nil).Orders {
		if o.Id == id {
			return o
		}
	}
	t.fail("待出餐沒有訂單 %s", id)
	return apigen.Order{Charges: &apigen.Charges{}}
}

func (t *story) serveOrder(id uuid.UUID, names ...string) { t.serve(t.takeoutOrder(id), names...) }

// closeDay 打烊清點。多半剛好，偶爾差幾塊錢。
func (t *story) closeDay(day int, previous *uuid.UUID) *uuid.UUID {
	s := t.script
	s.who = t.mei
	received, opening := 0, 5000
	if s.err == nil && previous != nil {
		s.err = s.cfg.Admin.QueryRow(s.ctx, `SELECT COALESCE(sum(b.total), 0), min(c.closing) FROM cash_counts c
			LEFT JOIN bills b ON b.location_id = c.location_id AND b.method = 'cash' AND b.paid_at >= c.counted_at
			WHERE c.id = $1`, *previous).Scan(&received, &opening)
	}
	difference, note := 0, ""
	switch {
	case day == -9:
		difference, note = -100, "找錯一張百元鈔，客人已經離開"
	case day == -4:
		difference, note = 50, "多 50 元，可能是零錢包裝少算"
	case t.rand.IntN(5) == 0:
		difference = t.rand.IntN(7) - 3
	}
	if day == -2 { // 數錯了，重新清點
		previous = t.count(day, 8, apigen.CashCountInput{Counted: opening + received - 1000, PreviousId: previous})
		previous = t.count(day, 15, apigen.CashCountInput{Counted: opening + received, PreviousId: previous, Replace: new(true)})
		return previous
	}
	previous = t.count(day, 10, apigen.CashCountInput{Counted: opening + received + difference, PreviousId: previous})
	if note != "" {
		s.put(main+"/cash-counts/"+previous.String()+"/note", apigen.CashCountNote{Note: note})
	}
	return previous
}

func (t *story) count(day, minute int, in apigen.CashCountInput) *uuid.UUID {
	id := t.create(main+"/cash-counts", in)
	t.sql(`UPDATE cash_counts SET counted_at = $2 WHERE id = $1`, id, t.on(day, 23, minute))
	return &id
}

var surnames = []string{"陳", "林", "黃", "張", "李", "王", "吳", "劉", "蔡", "楊", "許", "鄭", "謝", "郭", "洪"}

func (t *story) surname() string {
	return surnames[t.rand.IntN(len(surnames))] + []string{"先生", "小姐"}[t.rand.IntN(2)]
}
