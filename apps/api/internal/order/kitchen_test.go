package order_test

import (
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devprinter"
)

// kitchenFixture 有兩個出餐區：熱食的牛排、吧台的紅茶，以及沒有分區的鮭魚。
type kitchenFixture struct {
	fixture
	hot, bar, drinks uuid.UUID
	steak, tea, rare uuid.UUID
}

func setupKitchen(t *testing.T) kitchenFixture {
	t.Helper()
	f := kitchenFixture{fixture: setup(t)}
	const brand = "/brands/sushi-go"
	create := func(path string, body any) uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, post(path, body)).Id
	}
	f.hot, f.bar = create(brand+"/stations", apigen.StationInput{Name: "熱食"}), create(brand+"/stations", apigen.StationInput{Name: "吧台"})
	mains := create(brand+"/menu/categories", apigen.CategoryInput{Name: "主餐", StationId: &f.hot})
	f.drinks = create(brand+"/menu/categories", apigen.CategoryInput{Name: "飲料", StationId: &f.bar})
	f.steak = create(brand+"/menu/items", apigen.MenuItemInput{CategoryId: mains, Name: "牛排", Price: 500, OptionGroups: []apigen.MenuOptionGroupInput{
		{Name: "熟度", MinSelect: 1, MaxSelect: 1, Options: []apigen.MenuOptionInput{{Name: "三分熟"}, {Name: "全熟"}}},
	}})
	f.tea = create(brand+"/menu/items", apigen.MenuItemInput{CategoryId: f.drinks, Name: "紅茶", Price: 30, OptionGroups: []apigen.MenuOptionGroupInput{}})
	for _, c := range apitest.Want[apigen.Menu](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: brand + "/menu", As: amy}).Categories {
		for _, i := range c.Items {
			if i.Id == f.steak {
				f.rare = i.OptionGroups[0].Options[0].Id
			}
		}
	}
	return f
}

func (f kitchenFixture) printer(t *testing.T, name string) uuid.UUID {
	t.Helper()
	id, _ := f.machine(t, name)
	return id
}

func (f kitchenFixture) machine(t *testing.T, name string) (uuid.UUID, *devprinter.Printer) {
	t.Helper()
	address := apitest.Want[apigen.PrinterAddress](t, f.API, http.StatusCreated, post(main+"/printers", apigen.NewPrinter{Name: name})).Url
	list := apitest.Want[[]apigen.Printer](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/printers", As: amy})
	return list[len(list)-1].Id, devprinter.New(f.URL + "/printers/" + path.Base(address))
}

func (f kitchenFixture) assign(t *testing.T, printers ...apigen.StationPrinter) {
	t.Helper()
	if printers == nil {
		printers = []apigen.StationPrinter{}
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: main + "/kitchen-printers", As: amy, Body: apigen.KitchenPrintersInput{Printers: printers},
	})
}

func (f kitchenFixture) order(token string, request uuid.UUID, total int, lines ...apigen.OrderLineInput) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/visits/orders", Body: apigen.GuestOrderInput{Token: token, RequestId: request, Items: lines, ExpectedTotal: total}}
}

func (f kitchenFixture) steaks(n int) apigen.OrderLineInput {
	return apigen.OrderLineInput{ItemId: f.steak, Quantity: n, OptionIds: []uuid.UUID{f.rare}, Note: "不要洋蔥"}
}

func (f kitchenFixture) teas(n int) apigen.OrderLineInput {
	return apigen.OrderLineInput{ItemId: f.tea, Quantity: n, OptionIds: []uuid.UUID{}}
}

// take 取出這一台還沒印的單子，每張是一行一行的文字，之後不會再拿到。
func (f kitchenFixture) take(t *testing.T, printer uuid.UUID) []string {
	t.Helper()
	rows, err := f.DB.Admin.Query(t.Context(), `
		WITH done AS (
			UPDATE print_jobs SET state = 'printed', content = NULL, finished_at = now()
			WHERE printer_id = $1 AND finished_at IS NULL RETURNING id, OLD.content AS content
		)
		SELECT (SELECT string_agg(COALESCE(l->>'text', '--'), E'\n') FROM jsonb_array_elements(content->'lines') l) FROM done ORDER BY id`, printer)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tickets := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		tickets = append(tickets, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return tickets
}

// items 是單子上分隔線以下的內容。
func items(ticket string) string {
	_, body, _ := strings.Cut(ticket, "\n--\n")
	return body
}

func want(t *testing.T, what string, got []string, expected ...string) {
	t.Helper()
	bodies := make([]string, 0, len(got))
	for _, g := range got {
		bodies = append(bodies, items(g))
	}
	if !slices.Equal(bodies, expected) {
		t.Errorf("%s：預期 %q，實際 %q", what, expected, bodies)
	}
}

func TestKitchenTickets(t *testing.T) {
	t.Parallel()

	t.Run("沒有設定出單機，不產生工作", func(t *testing.T) {
		t.Parallel()
		f := setupKitchen(t)
		f.printer(t, "廚房")
		visit, token := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 30, f.teas(1)))
		var jobs int
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT count(*) FROM print_jobs").Scan(&jobs); err != nil || jobs != 0 {
			t.Errorf("預期沒有列印工作，實際 %d %v", jobs, err)
		}
		if p := apitest.Want[apigen.PendingOrders](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/orders", As: amy}); p.KitchenPrinting || len(p.Stations) != 2 {
			t.Errorf("預期不能補印、有兩個出餐區，實際 %+v", p)
		}
		o := f.visit(t, visit).Orders[0]
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "nothing_to_print", post(main+"/orders/"+o.Id.String()+"/reprint", nil))
	})

	t.Run("依出餐區分開印，重送不重複，被拒絕的不印", func(t *testing.T) {
		t.Parallel()
		f := setupKitchen(t)
		hot, bar := f.printer(t, "廚房"), f.printer(t, "吧台")
		f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: hot}, apigen.StationPrinter{StationId: &f.bar, PrinterId: bar})
		_, token := f.seat(t)
		salmon := f.lines(1)[0] // 沒有分區，也沒有設定出單機
		request := uuid.New()
		for range 2 {
			apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, request, 1090, f.steaks(2), f.teas(1), salmon))
		}
		got := f.take(t, hot)
		want(t, "熱食", got, "2× 牛排\n　三分熟\n　備註：不要洋蔥")
		want(t, "吧台", f.take(t, bar), "1× 紅茶")
		if head, _, _ := strings.Cut(got[0], "\n--\n"); !strings.HasPrefix(head, "A1\n#1　") || !strings.HasSuffix(head, "　熱食") {
			t.Errorf("最上面要有桌號、訂單號碼與出餐區，實際 %q", head)
		}
		if strings.Contains(got[0], "500") || strings.Contains(got[0], "1000") {
			t.Errorf("廚房單不印價格：%q", got[0])
		}

		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: main + "/availability/" + f.tea.String(), As: amy, Body: apigen.AvailabilityInput{Availability: apigen.SoldOut},
		})
		apitest.WantError(t, f.API, http.StatusConflict, "item_unavailable", f.order(token, uuid.New(), 530, f.steaks(1), f.teas(1)))
		want(t, "售完被拒絕時", f.take(t, hot))
	})

	t.Run("兩區用同一台仍然是兩張，沒有分區的也可以印，外帶印稱呼", func(t *testing.T) {
		t.Parallel()
		f := setupKitchen(t)
		p := f.printer(t, "廚房")
		f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: p}, apigen.StationPrinter{StationId: &f.bar, PrinterId: p}, apigen.StationPrinter{PrinterId: p})
		apitest.Want[any](t, f.API, http.StatusCreated, post(main+"/orders", apigen.TakeoutOrderInput{
			CustomerName: "林小姐", RequestId: uuid.New(), ExpectedTotal: 590, Items: append(f.lines(1), f.teas(1), f.steaks(1)),
		}))
		got := f.take(t, p)
		want(t, "三區", got, "1× 牛排\n　三分熟\n　備註：不要洋蔥", "1× 紅茶", "1× 鮭魚\n　備註：不要芥末")
		if !strings.HasPrefix(got[0], "外帶 林小姐\n") {
			t.Errorf("外帶要印稱呼：%q", got[0])
		}
	})

	t.Run("取消與補印", func(t *testing.T) {
		t.Parallel()
		f := setupKitchen(t)
		hot, bar := f.printer(t, "廚房"), f.printer(t, "吧台")
		f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: hot}, apigen.StationPrinter{StationId: &f.bar, PrinterId: bar})
		visit, token := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 590, f.teas(3), f.steaks(1)))
		f.take(t, hot)
		f.take(t, bar)
		tea := f.visit(t, visit).Orders[0].Items[0]
		order := f.visit(t, visit).Orders[0]

		// 下單之後才把飲料搬到熱食，取消單仍然印到正在做的吧台。
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: "/brands/sushi-go/menu/categories/" + f.drinks.String(), As: amy, Body: apigen.CategoryInput{Name: "飲料", StationId: &f.hot},
		})
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(tea, 1))
		got := f.take(t, bar)
		want(t, "取消 3 份中的 1 份", got, "1× 紅茶")
		if len(got) == 1 && !strings.HasPrefix(got[0], "【取消】\nA1\n") {
			t.Errorf("取消單要看得出是取消：%q", got[0])
		}
		want(t, "取消紅茶時的熱食", f.take(t, hot))

		apitest.Want[any](t, f.API, http.StatusNoContent, post(main+"/orders/"+order.Id.String()+"/reprint", nil))
		got = f.take(t, bar)
		want(t, "補印只印沒有取消的", got, "2× 紅茶")
		if len(got) == 1 && !strings.HasPrefix(got[0], "【補印】\n") {
			t.Errorf("補印的單子要標示：%q", got[0])
		}
		want(t, "補印熱食", f.take(t, hot), "1× 牛排\n　三分熟\n　備註：不要洋蔥")
		if got := f.Do(t, apitest.Request{Method: "POST", Path: "/brands/ben-shop/locations/main/orders/" + order.Id.String() + "/reprint", As: ben}).Code; got < 400 {
			t.Errorf("別的品牌不能補印，實際 %d", got)
		}
	})

	t.Run("刪除出餐區後算在沒有分區，移除出單機後不印", func(t *testing.T) {
		t.Parallel()
		f := setupKitchen(t)
		hot, rest := f.printer(t, "廚房"), f.printer(t, "櫃台")
		f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: hot}, apigen.StationPrinter{PrinterId: rest})
		visit, token := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 1000, f.steaks(2)))
		f.take(t, hot)
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: "/brands/sushi-go/stations/" + f.hot.String(), As: amy})
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(f.visit(t, visit).Orders[0].Items[0], 1))
		want(t, "刪除出餐區後取消", f.take(t, rest), "1× 牛排\n　三分熟\n　備註：不要洋蔥")

		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/printers/" + rest.String(), As: amy})
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 500, f.steaks(1)))
		want(t, "移除出單機後", f.take(t, rest))
	})

	t.Run("設定只接受自己門市的出單機與品牌的出餐區", func(t *testing.T) {
		t.Parallel()
		f := setupKitchen(t)
		p := f.printer(t, "廚房")
		unknown := uuid.New()
		for why, printers := range map[string][]apigen.StationPrinter{
			"不存在的出單機": {{StationId: &f.hot, PrinterId: unknown}},
			"不存在的出餐區": {{StationId: &unknown, PrinterId: p}},
			"同一區兩台":   {{StationId: &f.hot, PrinterId: p}, {StationId: &f.hot, PrinterId: p}},
		} {
			got := apitest.Want[apigen.Error](t, f.API, http.StatusUnprocessableEntity, apitest.Request{
				Method: "PUT", Path: main + "/kitchen-printers", As: amy, Body: apigen.KitchenPrintersInput{Printers: printers},
			})
			if got.Code != "kitchen_printer_invalid" {
				t.Errorf("%s：收到 %s", why, got.Code)
			}
		}
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "station_not_found", post("/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "x", StationId: &unknown}))
	})
}

// 真的送到出單機：從點餐到印出來整條路都通。
func TestKitchenTicketReachesPrinter(t *testing.T) {
	t.Parallel()
	f := setupKitchen(t)
	id, machine := f.machine(t, "廚房")
	f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: id})
	_, token := f.seat(t)
	apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 500, f.steaks(1)))
	if worked, err := machine.Poll(t.Context()); !worked || err != nil || len(machine.Printed()) != 1 {
		t.Errorf("預期印出一張，實際 %v %v", worked, err)
	}
}

func (f kitchenFixture) reprint(order uuid.UUID) apitest.Request {
	return post(main+"/orders/"+order.String()+"/reprint", nil)
}

// 一次只有一個熱食出單機的店，用來測各種容易出錯的情況。
func setupHotOnly(t *testing.T) (f kitchenFixture, hot uuid.UUID, visit, token string) {
	t.Helper()
	f = setupKitchen(t)
	hot = f.printer(t, "廚房")
	f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: hot})
	visit, token = f.seat(t)
	return f, hot, visit, token
}

const oneSteak = "1× 牛排\n　三分熟\n　備註：不要洋蔥"

func TestKitchenTicketsTogether(t *testing.T) {
	t.Parallel()
	f, hot, visit, token := setupHotOnly(t)

	// 網路不穩，手機同時重送同一張訂單。
	same := f.order(token, uuid.New(), 500, f.steaks(1))
	if codes := f.Together(t, "locations", same, same, same); slices.ContainsFunc(codes, func(c int) bool { return c != http.StatusCreated }) {
		t.Fatalf("重送都要成功：%v", codes)
	}
	want(t, "同時重送同一張", f.take(t, hot), oneSteak)

	// 同桌的兩個人同時送出不同的訂單，兩張都要印。
	if codes := f.Together(t, "locations", f.order(token, uuid.New(), 500, f.steaks(1)), f.order(token, uuid.New(), 500, f.steaks(1))); !slices.Equal(codes, []int{201, 201}) {
		t.Fatalf("兩張都要成立：%v", codes)
	}
	want(t, "同時送出兩張", f.take(t, hot), oneSteak, oneSteak)

	// 兩個店員同時取消同一份，只有一個成功，也只印一張取消。
	item := f.visit(t, visit).Orders[0].Items[0]
	codes := f.Together(t, "order_items", cancel(item, 1), cancel(item, 1))
	if slices.Sort(codes); codes[0] != http.StatusNoContent || codes[1] != http.StatusConflict {
		t.Errorf("只有一個取消成功：%v", codes)
	}
	want(t, "同時取消", f.take(t, hot), oneSteak)

	// 兩個店長同時儲存設定，後來的整組取代，不會出錯。
	save := apitest.Request{Method: "PUT", Path: main + "/kitchen-printers", As: amy, Body: apigen.KitchenPrintersInput{
		Printers: []apigen.StationPrinter{{StationId: &f.hot, PrinterId: hot}, {PrinterId: hot}},
	}}
	if codes := f.Together(t, "locations", save, save); !slices.Equal(codes, []int{204, 204}) {
		t.Errorf("同時儲存設定：%v", codes)
	}
}

func TestKitchenTicketsEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("全部取消後沒有東西可以補印", func(t *testing.T) {
		t.Parallel()
		f, hot, visit, token := setupHotOnly(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 1000, f.steaks(2)))
		order := f.visit(t, visit).Orders[0]
		apitest.Want[any](t, f.API, http.StatusNoContent, cancel(order.Items[0], 2))
		f.take(t, hot)
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "nothing_to_print", f.reprint(order.Id))
		want(t, "全部取消後補印", f.take(t, hot))
	})

	t.Run("取消被拒絕就不印", func(t *testing.T) {
		t.Parallel()
		f, hot, visit, token := setupHotOnly(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 1000, f.steaks(2)))
		f.take(t, hot)
		item := f.visit(t, visit).Orders[0].Items[0]
		apitest.Want[any](t, f.API, http.StatusNoContent, served(item, 1)) // 上菜不印
		if code := f.Do(t, cancel(item, 1)).Code; code != http.StatusConflict {
			t.Errorf("拿舊的版本取消要被拒絕，實際 %d", code)
		}
		item = f.visit(t, visit).Orders[0].Items[0]
		if code := f.Do(t, cancel(item, 2)).Code; code < 400 {
			t.Errorf("不能取消已經上的，實際 %d", code)
		}
		want(t, "被拒絕的取消與上菜", f.take(t, hot))
	})

	t.Run("換桌不重印，之後補印是新的桌號；併桌印出每一張", func(t *testing.T) {
		t.Parallel()
		f, hot, visit, token := setupHotOnly(t)
		b1, b2 := f.AddTable(t, main, amy, "B1", 4), f.AddTable(t, main, amy, "B2", 4)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 500, f.steaks(1)))
		f.take(t, hot)
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: visit + "/tables", As: amy, Body: apigen.VisitTablesInput{TableIds: []uuid.UUID{b1, b2}},
		})
		want(t, "換桌", f.take(t, hot))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.reprint(f.visit(t, visit).Orders[0].Id))
		if got := f.take(t, hot); len(got) != 1 || !strings.HasPrefix(got[0], "【補印】\nB1、B2\n") {
			t.Errorf("要印新的桌號，不能有原本的 A1：%q", got)
		}
	})

	t.Run("換了出單機，之後的單子印到新的那一台", func(t *testing.T) {
		t.Parallel()
		f, hot, _, token := setupHotOnly(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 500, f.steaks(1)))
		other := f.printer(t, "新的")
		f.assign(t, apigen.StationPrinter{StationId: &f.hot, PrinterId: other})
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 1000, f.steaks(2)))
		want(t, "換之前的留在原本那一台", f.take(t, hot), oneSteak)
		want(t, "換之後的", f.take(t, other), "2× 牛排\n　三分熟\n　備註：不要洋蔥")
		f.assign(t) // 全部改成不印
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 500, f.steaks(1)))
		want(t, "改成不印", append(f.take(t, hot), f.take(t, other)...))
	})

	t.Run("店員可以取消與補印，但不能改設定", func(t *testing.T) {
		t.Parallel()
		f, hot, _, token := setupHotOnly(t)
		const pin = "640719"
		apitest.Want[any](t, f.API, http.StatusCreated, post(main+"/staff", apigen.NewStaff{DisplayName: "小陳", EmployeeNumber: "101", Pin: pin}))
		operator := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, apitest.Request{
			Method: "POST", Path: "/device/operator", Device: f.bindDevice(t), Body: apigen.PinCredential{EmployeeNumber: "101", Pin: pin},
		}).Token
		f.report(t, f.bindDevice(t), true)
		apitest.Want[any](t, f.API, http.StatusCreated, f.order(token, uuid.New(), 500, f.steaks(1)))
		f.take(t, hot)
		order := f.pending(t)[0].Id
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "POST", Path: main + "/orders/" + order.String() + "/reprint", Operator: operator})
		want(t, "店員補印", f.take(t, hot), oneSteak)
		for _, r := range []apitest.Request{
			{Method: "PUT", Path: main + "/kitchen-printers", Body: apigen.KitchenPrintersInput{Printers: []apigen.StationPrinter{}}},
			{Method: "POST", Path: "/brands/sushi-go/stations", Body: apigen.StationInput{Name: "x"}},
			{Method: "DELETE", Path: "/brands/sushi-go/stations/" + f.hot.String()},
		} {
			r.Operator = operator
			if code := f.Do(t, r).Code; code != http.StatusUnauthorized {
				t.Errorf("店員不能 %s %s，實際 %d", r.Method, r.Path, code)
			}
		}
		if code := f.Do(t, f.reprint(uuid.New())).Code; code != http.StatusNotFound {
			t.Errorf("不存在的訂單，實際 %d", code)
		}
	})

	t.Run("每家門市各自設定，不能用別家門市的出單機", func(t *testing.T) {
		t.Parallel()
		f, hot, _, _ := setupHotOnly(t)
		f.Subscribe(t, "sushi-go", amy)
		const taipei = "/brands/sushi-go/locations/taipei"
		apitest.Want[any](t, f.API, http.StatusCreated, post("/brands/sushi-go/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "kitchen_printer_invalid", apitest.Request{
			Method: "PUT", Path: taipei + "/kitchen-printers", As: amy, Body: apigen.KitchenPrintersInput{Printers: []apigen.StationPrinter{{PrinterId: hot}}},
		})
		got := apitest.Want[apigen.KitchenPrinters](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: taipei + "/kitchen-printers", As: amy})
		if len(got.Printers) != 0 || len(got.Stations) != 2 {
			t.Errorf("另一家門市還沒有設定：%+v", got)
		}
		apitest.Want[any](t, f.API, http.StatusCreated, post(taipei+"/orders", apigen.TakeoutOrderInput{
			CustomerName: "王", RequestId: uuid.New(), ExpectedTotal: 500, Items: []apigen.OrderLineInput{f.steaks(1)},
		}))
		want(t, "另一家門市的訂單", f.take(t, hot))
	})
}
