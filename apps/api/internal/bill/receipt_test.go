package bill_test

import (
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devlinepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/devprinter"
)

// 結帳明細與錢櫃。情境見 https://github.com/Alanwei0502/takotable/issues/169。

func (f fixture) machine(t *testing.T, location, name string) (uuid.UUID, *devprinter.Printer) {
	t.Helper()
	address := apitest.Want[apigen.PrinterAddress](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: location + "/printers", As: amy, Body: apigen.NewPrinter{Name: name},
	}).Url
	list := apitest.Want[[]apigen.Printer](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: location + "/printers", As: amy})
	return list[len(list)-1].Id, devprinter.New(f.URL + "/printers/" + path.Base(address))
}

func counterPrinter(id *uuid.UUID) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/counter-printing", As: amy, Body: apigen.CounterPrinting{ReceiptPrinterId: id}}
}

// setupCounter 是櫃台有出單機與錢櫃的店。
func setupCounter(t *testing.T) (fixture, uuid.UUID, *devprinter.Printer) {
	t.Helper()
	f := setup(t)
	id, p := f.machine(t, main, "櫃台")
	apitest.Want[any](t, f.API, http.StatusNoContent, counterPrinter(&id))
	return f, id, p
}

// wantCounter 讓出單機把工作做完，確認到目前為止總共印了幾張、錢櫃開了幾次。
func wantCounter(t *testing.T, what string, p *devprinter.Printer, pages, drawer int) {
	t.Helper()
	for range 20 {
		worked, err := p.Poll(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			if len(p.Printed()) != pages || p.Drawer() != drawer {
				t.Errorf("%s：預期共印 %d 張、開 %d 次錢櫃，實際 %d、%d", what, pages, drawer, len(p.Printed()), p.Drawer())
			}
			return
		}
	}
	t.Fatalf("%s：一直拿到工作，沒有停下來", what)
}

// waiting 是還沒印的明細，一行一行的文字，左右用 | 隔開。
func (f fixture) waiting(t *testing.T) string {
	t.Helper()
	var s string
	if err := f.DB.Admin.QueryRow(t.Context(), `
		SELECT string_agg(concat_ws('|', COALESCE(l->>'text', '--'), l->>'right'), E'\n')
		FROM print_jobs, jsonb_array_elements(content->'lines') l WHERE finished_at IS NULL`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (f fixture) later(t *testing.T, minutes int) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE print_jobs SET created_at = created_at - make_interval(mins => $1)", minutes); err != nil {
		t.Fatal(err)
	}
}

func withReceipt(in apigen.CheckoutInput) apigen.CheckoutInput {
	yes := true
	in.PrintReceipt = &yes
	return in
}

func (f fixture) openDrawer() apitest.Request { return f.post(main+"/cash-drawer/open", nil) }

func (f fixture) reprint(bill uuid.UUID) apitest.Request {
	return f.post(main+"/bills/"+bill.String()+"/receipt", nil)
}

func TestCashDrawer(t *testing.T) {
	t.Parallel()

	t.Run("現金才開，預設不印明細", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		f.dineAndPay(t, 1, cash(60))
		wantCounter(t, "現金", p, 0, 1)
		f.dineAndPay(t, 1, card(60))
		method := f.paymentMethod(t, "街口支付")
		f.dineAndPay(t, 1, apigen.CheckoutInput{ExpectedTotal: 60, Method: apigen.CheckoutInputMethodOther, CustomMethodId: &method})
		wantCounter(t, "信用卡與自訂付款方式", p, 0, 1)
		f.dineAndPay(t, 1, receivedAt(cash(60), lastNight(t)))
		wantCounter(t, "補登：錢早就收了", p, 0, 1)
		f.dineAndPay(t, 1, withReceipt(cash(60)))
		wantCounter(t, "要印明細時，同一件工作也開錢櫃", p, 1, 2)
		f.dineAndPay(t, 1, withReceipt(card(60)))
		wantCounter(t, "刷卡只印明細", p, 2, 2)
	})

	t.Run("LINE Pay 付款與作廢都不開", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.setLinePay(devlinepay.ChannelID, devlinepay.ChannelSecret))
		v := f.dine(t)
		token, id := f.start(t, v.pay(60))
		f.LinePay.Authorize(id)
		wantStatus(t, f.confirm(t, token), apigen.Paid)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(f.bills(t).Bills[0].Id, "1", good))
		wantCounter(t, "LINE Pay", p, 0, 0)
	})

	t.Run("作廢現金帳單要退錢所以開，刷卡或沒有核准不開", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		byCard, _ := f.dineAndPay(t, 1, card(60))
		byCash, _ := f.dineAndPay(t, 1, cash(60))
		wantCounter(t, "結帳", p, 0, 1)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(byCard, "1", good))
		if code := f.Do(t, f.void(byCash, "101", good)).Code; code < 400 {
			t.Errorf("店員不能自己核准，實際 %d", code)
		}
		wantCounter(t, "刷卡的作廢與沒有核准的", p, 0, 1)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(byCash, "1", good))
		if code := f.Do(t, f.void(byCash, "1", good)).Code; code != http.StatusNotFound {
			t.Errorf("不能作廢兩次，實際 %d", code)
		}
		wantCounter(t, "作廢現金帳單", p, 0, 2)
	})

	t.Run("兩個人同時結同一桌，只開一次、只印一張", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		checkout := f.post(visit+"/checkout", withReceipt(cash(60)))
		codes := f.Together(t, "visits", checkout, checkout)
		if slices.Sort(codes); !slices.Equal(codes, []int{201, 409}) {
			t.Errorf("只有一個成功，實際 %v", codes)
		}
		wantCounter(t, "同時結帳", p, 1, 1)
	})

	t.Run("金額不對、折到 0 元都不開", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		apitest.WantError(t, f.API, http.StatusConflict, "total_changed", f.post(visit+"/checkout", withReceipt(cash(50))))
		wantCounter(t, "被拒絕的結帳", p, 0, 0)
		free := f.amountOff(t, "招待", 1000)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &free))
		bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", withReceipt(cash(0)))).Id
		wantCounter(t, "沒有收錢", p, 1, 0)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
		wantCounter(t, "沒有錢要退", p, 1, 0)
	})

	t.Run("超過 1 分鐘才恢復：明細照印，錢櫃不開", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		f.dineAndPay(t, 1, cash(60))
		f.dineAndPay(t, 1, withReceipt(cash(60)))
		f.later(t, 2)
		wantCounter(t, "離線恢復", p, 1, 0)
		f.dineAndPay(t, 1, cash(60))
		wantCounter(t, "之後照常", p, 1, 1)
	})

	t.Run("回報送不出去：明細會重複印，錢櫃不會再開", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		f.dineAndPay(t, 1, withReceipt(cash(60)))
		p.LoseNextConfirmation()
		wantCounter(t, "有明細", p, 2, 1)
		f.dineAndPay(t, 1, cash(60))
		p.LoseNextConfirmation()
		wantCounter(t, "只開錢櫃", p, 2, 2)
	})

	t.Run("較舊的韌體回報時沒有編號，不會把還沒印的當成印完", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		f.dineAndPay(t, 1, cash(60)) // 只開錢櫃
		f.dineAndPay(t, 1, withReceipt(card(60)))
		at := "/printers/" + path.Base(p.URL)
		if code := f.Do(t, apitest.Request{Method: "GET", Path: at}).Code; code != http.StatusOK {
			t.Fatalf("取走開錢櫃的工作，實際 %d", code)
		}
		if code := f.Do(t, apitest.Request{Method: "DELETE", Path: at + "?code=200"}).Code; code != http.StatusOK {
			t.Fatalf("回報，實際 %d", code)
		}
		wantCounter(t, "後面的明細還在", p, 1, 0)
	})

	t.Run("由別台代印時，明細與錢櫃都由那一台處理", func(t *testing.T) {
		t.Parallel()
		f, id, broken := setupCounter(t)
		by, p := f.machine(t, main, "吧台")
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: main + "/printers/" + id.String(), As: amy, Body: apigen.PrinterInput{Name: "櫃台", SubstituteId: &by},
		})
		f.dineAndPay(t, 1, withReceipt(cash(60)))
		f.dineAndPay(t, 1, cash(60))
		wantCounter(t, "壞掉的那一台", broken, 0, 0)
		wantCounter(t, "代印的那一台", p, 1, 2)
	})
}

func TestOpenCashDrawer(t *testing.T) {
	t.Parallel()
	f := setup(t)
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "receipt_printer_missing", f.openDrawer())

	id, p := f.machine(t, main, "櫃台")
	apitest.Want[any](t, f.API, http.StatusNoContent, counterPrinter(&id))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.openDrawer())
	wantCounter(t, "不結帳直接開", p, 0, 1)
	if actor, location := f.auditDetail(t, "drawer_opened", "location"); actor != "小陳" || location != "總店" {
		t.Errorf("操作紀錄要有成員與門市：%s %s", actor, location)
	}

	// 出單機沒有連線：開不了，要直接告訴店員，也不能留下「打開過」的紀錄。
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE printers SET polled_at = now() - interval '3 minutes'"); err != nil {
		t.Fatal(err)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "drawer_offline", f.openDrawer())
	var opened int
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action = 'drawer_opened'").Scan(&opened); err != nil || opened != 1 {
		t.Errorf("預期只有一筆紀錄，實際 %d %v", opened, err)
	}
	wantCounter(t, "恢復連線", p, 0, 1)

	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/printers/" + id.String(), As: amy})
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "receipt_printer_missing", f.openDrawer())
	if code := f.Do(t, apitest.Request{Method: "POST", Path: main + "/cash-drawer/open"}).Code; code != http.StatusUnauthorized {
		t.Errorf("沒有登入不能開，實際 %d", code)
	}
}

func TestReceipt(t *testing.T) {
	t.Parallel()

	t.Run("內用：餐點、折扣、服務費與總額和帳單相同，取消的不列", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupCounter(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, setServiceCharge(10))
		visit := f.seat(t)
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(20)))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		extra := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, Operator: f.operator}).Orders[1].Items[0]
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(main+"/order-items/"+extra.Id.String()+"/cancel", apigen.CancelInput{Version: extra.Version, Quantity: 1}))
		off := f.percentOff(t, "九折", 10)
		apitest.Want[any](t, f.API, http.StatusNoContent, f.apply(visit, &off))
		charges := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, Operator: f.operator}).Charges
		wantCharges(t, charges, "九折", 120, 108, 1188)
		bill := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(visit+"/checkout", withReceipt(cash(1188)))).Id

		got := f.waiting(t)
		if !strings.HasPrefix(got, "壽司購\n總店\n結帳明細\n--\nA1\n20") {
			t.Errorf("最上面要有品牌、門市、桌號與時間：%q", got)
		}
		if want := "--\n20× 鮭魚|$1,200\n--\n小計|$1,200\n九折|-$120\n服務費|$108\n總計|$1,188\n付款方式|現金\n--\n非統一發票"; !strings.HasSuffix(got, want) {
			t.Errorf("預期結尾是 %q，實際 %q", want, got)
		}
		wantCounter(t, "結帳", p, 1, 1)

		// 補印的內容相同，不開錢櫃；客人離席之後也可以。
		apitest.Want[any](t, f.API, http.StatusNoContent, f.post(visit+"/end", nil))
		apitest.Want[any](t, f.API, http.StatusNoContent, f.reprint(bill))
		if again := f.waiting(t); again != got {
			t.Errorf("補印的內容應該相同：%q", again)
		}
		wantCounter(t, "補印", p, 2, 1)

		apitest.Want[any](t, f.API, http.StatusNoContent, f.void(bill, "1", good))
		apitest.WantError(t, f.API, http.StatusConflict, "bill_voided", f.reprint(bill))
		wantCounter(t, "作廢後不能補印", p, 2, 2)
	})

	t.Run("外帶：稱呼與訂單號碼，沒有折扣與服務費時不印小計", func(t *testing.T) {
		t.Parallel()
		f, _, _ := setupCounter(t)
		method := f.paymentMethod(t, "街口支付")
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(f.takeout(t, 2)+"/checkout", withReceipt(receivedAt(apigen.CheckoutInput{
			ExpectedTotal: 120, Method: apigen.CheckoutInputMethodOther, CustomMethodId: &method,
		}, lastNight(t)))))
		got, at := f.waiting(t), lastNight(t).Format("2006-01-02 15:04") // 補登的印實際收款的時間
		if want := "外帶 #1　林\n" + at + "\n--\n2× 鮭魚|$120\n--\n總計|$120\n付款方式|街口支付\n--\n非統一發票"; !strings.HasSuffix(got, want) {
			t.Errorf("預期結尾是 %q，實際 %q", want, got)
		}
	})

	t.Run("沒有設定出單機：勾了要印仍然能結帳，補印時說明原因", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		id, p := f.machine(t, main, "廚房") // 有出單機，但不是印明細用的
		bill, _ := f.dineAndPay(t, 1, withReceipt(cash(60)))
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "receipt_printer_missing", f.reprint(bill))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.reprint(uuid.New()))
		wantCounter(t, "沒有設定", p, 0, 0)

		// 設定之後又把出單機移除，也一樣不能擋下結帳。
		apitest.Want[any](t, f.API, http.StatusNoContent, counterPrinter(&id))
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/printers/" + id.String(), As: amy})
		f.dineAndPay(t, 1, withReceipt(cash(60)))
	})
}

func TestCounterPrintingSettings(t *testing.T) {
	t.Parallel()
	f, id, _ := setupCounter(t)
	get := func() *uuid.UUID {
		t.Helper()
		return apitest.Want[apigen.CounterPrinting](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/counter-printing", As: amy}).ReceiptPrinterId
	}
	if got := get(); got == nil || *got != id {
		t.Errorf("預期是櫃台那一台，實際 %v", got)
	}
	f.Subscribe(t, "sushi-go", amy)
	const taipei = "/brands/sushi-go/locations/taipei"
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"}})
	elsewhere, _ := f.machine(t, taipei, "台北的")
	unknown := uuid.New()
	for _, bad := range []*uuid.UUID{&elsewhere, &unknown} {
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "printer_not_found", counterPrinter(bad))
	}
	byStaff := counterPrinter(nil)
	byStaff.As, byStaff.Operator = "", f.operator
	if code := f.Do(t, byStaff).Code; code != http.StatusUnauthorized {
		t.Errorf("店員不能改設定，實際 %d", code)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, counterPrinter(nil))
	if got := get(); got != nil {
		t.Errorf("預期改成不印，實際 %v", got)
	}
}
