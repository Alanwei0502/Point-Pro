package live_test

import (
	"bufio"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

const (
	amy   = "amy@example.com" // sushi-go 的管理者
	ben   = "ben@example.com" // 另一個品牌的管理者
	brand = "/brands/sushi-go"
)

// watch 開啟連線，回傳收到的事件名稱，不含 heartbeat。
func watch(t *testing.T, api *apitest.API, location string) <-chan string {
	t.Helper()
	all, events := connect(t, api, location), make(chan string, 10)
	go func() {
		defer close(events)
		for name := range all {
			if name != "ping" {
				events <- name
			}
		}
	}()
	return events
}

func connect(t *testing.T, api *apitest.API, location string) <-chan string {
	t.Helper()
	res := api.Stream(t, apitest.Request{Method: "GET", Path: brand + "/locations/" + location + "/events", As: amy})
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("連線失敗：%d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(res.Body)
	if !lines.Scan() { // 第一行代表已經訂閱完成
		t.Fatal("連線沒有送出任何內容")
	}
	events := make(chan string, 10)
	go func() {
		defer close(events)
		for lines.Scan() {
			if name, ok := cutEvent(lines.Text()); ok {
				events <- name
			}
		}
	}()
	return events
}

func cutEvent(line string) (string, bool) {
	const prefix = "event: "
	if len(line) <= len(prefix) || line[:len(prefix)] != prefix {
		return "", false
	}
	return line[len(prefix):], true
}

// 瀏覽器看不到 SSE 的註解，所以 heartbeat 要是事件，才能發現連線已經無聲無息地斷掉。
func TestHeartbeat(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	apitest.Want[any](t, api, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: amy, Body: apigen.NewBrand{
		Slug: "sushi-go", Name: "x", DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
	}})
	events := connect(t, api, "main")
	deadline := time.After(20 * time.Second)
	for {
		select {
		case e := <-events:
			if e == "ping" {
				return
			}
		case <-deadline:
			t.Fatal("一段時間沒有變動時，應該收到 heartbeat")
		}
	}
}

func TestWatchLocation(t *testing.T) {
	api := apitest.New(t)
	as := func(method, path string, body any) apitest.Request {
		return apitest.Request{Method: method, Path: path, As: amy, Body: body}
	}
	for owner, slug := range map[string]string{amy: "sushi-go", ben: "ben-shop"} {
		r := as("POST", "/brands", apigen.NewBrand{Slug: slug, Name: slug, DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"}})
		r.As = owner
		apitest.Want[any](t, api, http.StatusCreated, r)
	}
	api.Subscribe(t, "sushi-go", amy) // 免費方案只能有一家門市
	apitest.Want[any](t, api, http.StatusCreated, as("POST", brand+"/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
	category := apitest.Want[apigen.Created](t, api, http.StatusCreated, as("POST", brand+"/menu/categories", apigen.CategoryInput{Name: "壽司"})).Id
	salmon := apitest.Want[apigen.Created](t, api, http.StatusCreated, as("POST", brand+"/menu/items", apigen.MenuItemInput{
		CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{},
	})).Id
	soldOut := func(status int, item uuid.UUID) {
		t.Helper()
		apitest.Want[any](t, api, status, as("PUT", brand+"/locations/main/availability/"+item.String(), apigen.AvailabilityInput{Availability: "sold_out"}))
	}

	apitest.WantError(t, api, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: brand + "/locations/main/events", As: ben})
	apitest.WantError(t, api, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: brand + "/locations/main/events"})

	here, elsewhere := watch(t, api, "main"), watch(t, api, "taipei")
	// 剛開始接收通知時會請所有人重新讀取一次，可能發生在連線之後，先略過。
	settle(here)
	settle(elsewhere)

	soldOut(http.StatusNotFound, uuid.New()) // 失敗的操作不會通知
	select {
	case e := <-here:
		t.Errorf("沒有變動卻收到 %q", e)
	case <-time.After(300 * time.Millisecond):
	}

	soldOut(http.StatusNoContent, salmon)
	select {
	case e := <-here:
		if e != "changed" {
			t.Errorf("預期 changed，收到 %q", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("沒有收到變動")
	}
	select {
	case e := <-elsewhere:
		t.Errorf("別家門市不應該收到：%q", e)
	case <-time.After(300 * time.Millisecond):
	}

	// 菜單是整個品牌共用的，改價時每一家門市都要知道。
	settle(here)
	apitest.Want[any](t, api, http.StatusNoContent, as("PUT", brand+"/menu/items/"+salmon.String(), apigen.MenuItemInput{
		CategoryId: category, Name: "鮭魚", Price: 70, OptionGroups: []apigen.MenuOptionGroupInput{},
	}))
	for name, events := range map[string]<-chan string{"總店": here, "台北店": elsewhere} {
		select {
		case <-events:
		case <-time.After(5 * time.Second):
			t.Errorf("%s沒有收到改價的通知", name)
		}
	}
}

func settle(events <-chan string) {
	for {
		select {
		case <-events:
		case <-time.After(300 * time.Millisecond):
			return
		}
	}
}

// 門市的畫面不用重新整理，靠的是每一種操作都有送出通知；漏掉一種，廚房或櫃台就會看到舊的畫面。
func TestEveryOperationIsAnnounced(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	const main = brand + "/locations/main"
	as := func(method, path string, body any) apitest.Request {
		return apitest.Request{Method: method, Path: path, As: amy, Body: body}
	}
	create := func(path string, body any) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, api, http.StatusCreated, as("POST", path, body)).Id
	}
	apitest.Want[any](t, api, http.StatusCreated, as("POST", "/brands", apigen.NewBrand{Slug: "sushi-go", Name: "x", DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"}}))
	pin := apigen.PinCredential{EmployeeNumber: "1", Pin: "274913"}
	apitest.Want[any](t, api, http.StatusNoContent, as("PUT", brand+"/pin", pin))
	category := create(brand+"/menu/categories", apigen.CategoryInput{Name: "壽司"})
	salmon := create(brand+"/menu/items", apigen.MenuItemInput{CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{}})
	table, another := api.AddTable(t, main, amy, "A1", 4), api.AddTable(t, main, amy, "A2", 4)
	var hours []apigen.OpeningHours
	for d := range 7 {
		hours = append(hours, apigen.OpeningHours{Weekday: d, OpensAt: "11:00", ClosesAt: "21:00"})
	}
	apitest.Want[any](t, api, http.StatusNoContent, as("PUT", main+"/booking-rules", apigen.BookingRulesInput{SlotMinutes: 30, DiningMinutes: 90, BookingDays: 30, Hours: hours}))

	events := watch(t, api, "main")
	settle(events)
	announced := func(what string, do func()) {
		t.Helper()
		do()
		select {
		case <-events:
		case <-time.After(5 * time.Second):
			t.Errorf("%s之後沒有通知", what)
		}
		settle(events)
	}
	ok := func(r apitest.Request) func() {
		return func() { apitest.Want[any](t, api, http.StatusNoContent, r) }
	}

	salmonAt := func(price int) apigen.MenuItemInput {
		return apigen.MenuItemInput{CategoryId: category, Name: "鮭魚", Price: price, OptionGroups: []apigen.MenuOptionGroupInput{}}
	}
	var tuna uuid.UUID
	announced("新增餐點", func() { tuna = create(brand+"/menu/items", salmonAt(70)) })
	announced("改價", ok(as("PUT", brand+"/menu/items/"+tuna.String(), salmonAt(80))))
	announced("刪除餐點", ok(as("DELETE", brand+"/menu/items/"+tuna.String(), nil)))

	tomorrow := time.Now().In(time.FixedZone("Asia/Taipei", 8*60*60)).AddDate(0, 0, 1)
	at := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 18, 0, 0, 0, tomorrow.Location())
	var reservation, visit, bill uuid.UUID
	announced("訂位", func() {
		reservation = create(main+"/reservations", apigen.NewStaffReservation{RequestId: uuid.New(), StartsAt: at, PartySize: 2, Name: "林", Phone: "0912345678"})
	})
	announced("修改訂位", ok(as("PUT", main+"/reservations/"+reservation.String(), apigen.StaffReservationInput{StartsAt: at, PartySize: 3, Name: "林", Phone: "0912345678"})))
	announced("取消訂位", ok(as("POST", main+"/reservations/"+reservation.String()+"/cancel", nil)))
	var waiting uuid.UUID
	announced("登記候位", func() {
		waiting = apitest.Want[apigen.WaitlistEntry](t, api, http.StatusCreated, as("POST", main+"/waitlist", apigen.WaitlistInput{RequestId: uuid.New(), Name: "林", PartySize: 2})).Id
	})
	announced("叫號", ok(as("POST", main+"/waitlist/"+waiting.String()+"/call", nil)))
	announced("開放顧客自己候位", ok(as("PUT", main+"/guest-waitlist", apigen.GuestWaitlistSetting{Open: true})))
	var progress string
	announced("顧客自己登記候位", func() {
		progress = apitest.Want[apigen.WaitlistToken](t, api, http.StatusCreated, apitest.Request{
			Method: "POST", Path: "/shops/sushi-go/locations/main/waitlist", Body: apigen.GuestWaitlistInput{RequestId: uuid.New(), Name: "陳", Phone: "0912-345-678", PartySize: 2},
		}).Token
	})
	announced("顧客取消候位", ok(apitest.Request{Method: "POST", Path: "/waitlist/cancel", Body: apigen.WaitlistToken{Token: progress}}))
	announced("移除候位", ok(as("POST", main+"/waitlist/"+waiting.String()+"/remove", nil)))
	announced("入座", func() {
		visit = create(main+"/visits", apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{table}})
	})
	path := main + "/visits/" + visit.String()
	announced("換桌", ok(as("PUT", path+"/tables", apigen.VisitTablesInput{TableIds: []uuid.UUID{another}})))
	announced("點餐", func() {
		create(path+"/orders", apigen.OrderInput{RequestId: uuid.New(), ExpectedTotal: 180, Items: []apigen.OrderLineInput{{ItemId: salmon, Quantity: 3, OptionIds: []uuid.UUID{}}}})
	})
	item := func(action, method string, body func(version int) any) apitest.Request {
		i := apitest.Want[apigen.Visit](t, api, http.StatusOK, as("GET", path, nil)).Orders[0].Items[0]
		return as(method, main+"/order-items/"+i.Id.String()+"/"+action, body(i.Version))
	}
	announced("上菜", ok(item("served", "PUT", func(v int) any { return apigen.ServedInput{Version: v, ServedQuantity: 1} })))
	announced("取消品項", ok(item("cancel", "POST", func(v int) any { return apigen.CancelInput{Version: v, Quantity: 1} })))
	guest := strings.TrimPrefix(apitest.Want[apigen.OrderLink](t, api, http.StatusCreated, as("POST", path+"/order-link", nil)).Url, "http://sushi-go.takotable.test/o/")
	announced("客人呼叫店員", ok(apitest.Request{Method: "POST", Path: "/visits/call", Body: apigen.StaffCallInput{Token: guest, Kind: apigen.Help}}))
	announced("處理客人的呼叫", ok(as("DELETE", path+"/calls/help", nil)))
	device := apitest.Want[apigen.DeviceCredential](t, api, http.StatusCreated, as("POST", main+"/devices", apigen.DeviceInput{Name: "廚房"})).Token
	inKitchen := func() {
		screen := apigen.PresenceKitchen
		apitest.Want[any](t, api, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/device/presence", Device: device, Body: apigen.ReportPresenceJSONBody{Watching: true, Screen: &screen}})
	}
	inKitchen()
	settle(events)
	if _, err := api.DB.Admin.Exec(t.Context(), "UPDATE devices SET kitchen_seen_at = now() - interval '2 minutes'"); err != nil {
		t.Fatal(err)
	}
	announced("廚房的畫面恢復", inKitchen)
	deviceID := apitest.Want[[]apigen.Device](t, api, http.StatusOK, as("GET", main+"/devices", nil))[0].Id.String()
	announced("不用再提醒廚房的畫面", ok(as("DELETE", main+"/devices/"+deviceID+"/kitchen-screen", nil)))
	registerID := uuid.MustParse(deviceID)
	announced("指定離線收銀機", ok(as("PUT", main+"/offline-register", apigen.OfflineRegisterInput{DeviceId: &registerID})))
	announced("取消離線收銀機", ok(as("PUT", main+"/offline-register", apigen.OfflineRegisterInput{})))
	announced("暫停點餐", ok(as("PUT", main+"/ordering-pause", apigen.OrderingPauseInput{Minutes: 15})))
	announced("恢復點餐", ok(as("DELETE", main+"/ordering-pause", nil)))
	announced("新增出單機", func() {
		apitest.Want[any](t, api, http.StatusCreated, as("POST", main+"/printers", apigen.NewPrinter{Name: "廚房"}))
	})
	printer := main + "/printers/" + apitest.Want[[]apigen.Printer](t, api, http.StatusOK, as("GET", main+"/printers", nil))[0].Id.String()
	announced("修改出單機", ok(as("PUT", printer, apigen.PrinterInput{Name: "吧台"})))
	announced("設定廚房單", ok(as("PUT", main+"/kitchen-printers", apigen.KitchenPrintersInput{Printers: []apigen.StationPrinter{}})))
	announced("設定櫃台的列印", ok(as("PUT", main+"/counter-printing", apigen.CounterPrinting{})))
	announced("移除出單機", ok(as("DELETE", printer, nil)))
	parts := 2
	announced("拆帳", ok(as("PUT", path+"/split", apigen.SplitInput{ExpectedTotal: 120, Parts: &parts})))
	announced("取消拆帳", ok(as("DELETE", path+"/split", nil)))
	announced("結帳", func() { bill = create(path+"/checkout", apigen.CheckoutInput{ExpectedTotal: 120, Method: "cash"}) })
	announced("作廢帳單", ok(as("POST", main+"/bills/"+bill.String()+"/void", pin)))
	if _, err := api.DB.Admin.Exec(t.Context(), "UPDATE devices SET created_at = now() - interval '1 hour'"); err != nil {
		t.Fatal(err)
	}
	// 還沒付錢就離席：對不上，要有人處理。
	upload := apigen.OfflineRecordInput{Id: uuid.New(), At: time.Now(), SentAt: time.Now(), Operator: "小陳", Close: &apigen.OfflineSubject{VisitId: &visit}}
	announced("補傳離線紀錄", func() {
		apitest.Want[any](t, api, http.StatusOK, apitest.Request{Method: "POST", Path: "/device/offline-records", Device: device, Body: upload})
	})
	announced("離線紀錄處理好了", ok(as("POST", main+"/offline-records/"+upload.Id.String()+"/resolve", pin)))
	announced("未付款離開", ok(as("POST", path+"/leave-unpaid", pin)))
}
