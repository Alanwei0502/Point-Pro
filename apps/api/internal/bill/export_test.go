package bill_test

import (
	"encoding/csv"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 下載帳單明細。情境見 https://github.com/Alanwei0502/takotable/issues/188。

func exportPath(location string, from, until time.Time) string {
	return location + "/sales/export?from=" + apitest.Date(from) + "&until=" + apitest.Date(until)
}

// export 下載並解析，第一列是標題。
func (f fixture) export(t *testing.T, from, until time.Time) [][]string {
	t.Helper()
	res := f.Do(t, apitest.Request{Method: "GET", Path: exportPath(main, from, until), As: amy})
	if res.Code != http.StatusOK || !strings.HasPrefix(res.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("預期下載 CSV，實際 %d %s：%s", res.Code, res.Header().Get("Content-Type"), res.Body)
	}
	body, ok := strings.CutPrefix(res.Body.String(), "\ufeff")
	if !ok {
		t.Error("開頭沒有 BOM，Excel 開啟會變成亂碼")
	}
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (f fixture) set(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestExportSales(t *testing.T) {
	t.Parallel()
	f := setup(t)
	midnight := today(t)

	header := []string{"門市", "營業日", "付款時間", "桌號或外帶", "小計", "折扣名稱", "折扣", "服務費", "總額", "付款方式", "收款人", "作廢", "離線收銀"}
	if rows := f.export(t, midnight, midnight); len(rows) != 1 || !slices.Equal(rows[0], header) {
		t.Fatalf("沒有帳單時只有標題：%v", rows)
	}

	f.sell(t, midnight.AddDate(0, 0, -2).Add(-time.Second), cash(540), f.order(9)) // 範圍之前
	f.sell(t, midnight.AddDate(0, 0, -2), cash(60), f.order(1))
	f.sell(t, midnight.Add(-time.Second), card(120), f.order(2))
	voided, _ := f.sell(t, midnight.Add(-time.Hour), cash(300), f.order(5))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.void(voided, "1", good))
	f.sell(t, midnight, cash(480), f.order(8)) // 範圍之後

	rows := f.export(t, midnight.AddDate(0, 0, -2), midnight.AddDate(0, 0, -1))[1:]
	type line struct{ day, paid, total, method, voided string }
	var got []line
	for _, r := range rows {
		got = append(got, line{r[1], r[2], r[8], r[9], r[11]})
	}
	before, yesterday := apitest.Date(midnight.AddDate(0, 0, -2)), apitest.Date(midnight.AddDate(0, 0, -1))
	want := []line{
		{before, before + " 00:00", "60", "現金", ""},
		{yesterday, yesterday + " 23:00", "300", "現金", "作廢"},
		{yesterday, yesterday + " 23:59", "120", "信用卡", ""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("預期包含頭尾兩天、舊的在前面：\n%v\n實際：\n%v", want, got)
	}
}

func TestExportMatchesSales(t *testing.T) {
	t.Parallel()
	f := setup(t)
	midnight := today(t)
	f.sell(t, midnight, cash(60), f.order(1))
	// 補登與改天才重新結帳的，都算在原本那一天。
	f.dineAndPay(t, 2, receivedAt(cash(120), lastNight(t)))
	again, visit := f.sell(t, midnight.AddDate(0, 0, -3), cash(180), f.order(3))
	apitest.Want[any](t, f.API, http.StatusNoContent, f.void(again, "1", good))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", card(180)))

	byDay, total := map[string]int{}, 0
	rows := f.export(t, midnight.AddDate(0, 0, -6), midnight)[1:]
	for _, r := range rows {
		if r[11] == "" {
			n, err := strconv.Atoi(r[8])
			if err != nil {
				t.Fatalf("金額要是數字，會計才能加總：%q", r[8])
			}
			byDay[r[1]] += n
			total += n
		}
	}
	s := f.sales(t, 7)
	if total != 360 || total != s.Total {
		t.Errorf("沒有作廢的總額 %d 應該等於畫面上的營業額 %d", total, s.Total)
	}
	for _, d := range s.Days {
		if byDay[d.Date.String()] != d.Total {
			t.Errorf("%s 下載的是 %d，畫面是 %d", d.Date, byDay[d.Date.String()], d.Total)
		}
	}
	if !slices.ContainsFunc(rows, func(r []string) bool { return r[2] == lastNight(t).Format("2006-01-02 15:04") }) {
		t.Errorf("補登的要寫實際收款時間：%v", rows)
	}
}

func TestExportColumns(t *testing.T) {
	t.Parallel()
	f := setup(t)
	midnight := today(t)

	t.Run("折扣、服務費與自訂付款方式", func(t *testing.T) {
		bill, _ := f.sell(t, midnight, custom(60, f.paymentMethod(t, "街口支付")), f.order(1))
		f.set(t, "UPDATE bills SET total = 99, discount_name = '九折', discount = 10, service_charge = 9 WHERE id = $1", bill)
		r := f.export(t, midnight, midnight)[1]
		if !slices.Equal(r[4:10], []string{"100", "九折", "10", "9", "99", "街口支付"}) || r[10] == "" {
			t.Errorf("欄位不正確：%v", r)
		}
	})

	t.Run("併桌的兩張桌子都寫", func(t *testing.T) {
		f := setup(t)
		tables := []uuid.UUID{f.table, f.AddTable(t, main, amy, "B2", 4)}
		visit := main + "/visits/" + apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/visits", apigen.SeatInput{PartySize: 4, TableIds: tables})).Id.String()
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/orders", f.order(1)))
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(visit+"/checkout", cash(60)))
		if r := f.export(t, midnight, midnight)[1]; r[3] != "內用 A1、B2" {
			t.Errorf("桌號不正確：%q", r[3])
		}
	})

	t.Run("外帶寫號碼，不寫客人的稱呼", func(t *testing.T) {
		in := f.order(1)
		order := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, f.post(main+"/orders", apigen.TakeoutOrderInput{
			RequestId: in.RequestId, ExpectedTotal: in.ExpectedTotal, Items: in.Items, CustomerName: "王先生",
		})).Id
		apitest.Want[any](t, f.API, http.StatusCreated, f.post(main+"/orders/"+order.String()+"/checkout", cash(60)))
		rows := f.export(t, midnight, midnight)
		last := rows[len(rows)-1]
		if !strings.HasPrefix(last[3], "外帶 #") || strings.Contains(strings.Join(last, ""), "王先生") {
			t.Errorf("外帶的欄位不正確：%v", last)
		}
	})

	t.Run("顧客用手機付 LINE Pay，沒有收款人", func(t *testing.T) {
		f := setup(t)
		token, id := f.start(t, f.dine(t).pay(60))
		f.LinePay.Authorize(id)
		wantStatus(t, f.confirm(t, token), apigen.Paid)
		if r := f.export(t, midnight, midnight)[1]; r[9] != "LINE Pay" || r[10] != "" {
			t.Errorf("付款方式與收款人不正確：%v", r)
		}
	})

	t.Run("使用者輸入的文字不會被當成公式或日期，逗號與換行不會弄亂欄位", func(t *testing.T) {
		f.set(t, "UPDATE dining_tables SET name = '1-2'")
		for _, c := range []struct{ name, want string }{
			{"=1+1", "'=1+1"}, {"+886", "'+886"}, {"-5", "'-5"}, {"@SUM(A1)", "'@SUM(A1)"}, {"＝1+1", "'＝1+1"}, {"\t=1", "'\t=1"},
			{"九折=10%", "九折=10%"}, {"老闆, \"熟客\"\n折扣", "老闆, \"熟客\"\n折扣"},
		} {
			f.set(t, "UPDATE bills SET discount_name = $1, discount = 1, cashier = $1", c.name)
			r := f.export(t, midnight, midnight)[1]
			if len(r) != 13 || r[5] != c.want || r[10] != c.want || r[3] != "內用 1-2" {
				t.Errorf("%q 應該變成 %q：%q", c.name, c.want, r)
			}
		}
		f.set(t, "UPDATE locations SET name = '=本店' WHERE slug = 'main'")
		if r := f.export(t, midnight, midnight)[1]; r[0] != "'=本店" {
			t.Errorf("門市名稱也要處理：%q", r[0])
		}
	})
}

func TestExportRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	midnight := today(t)
	get := func(location string, from, until time.Time) apitest.Request {
		return apitest.Request{Method: "GET", Path: exportPath(location, from, until), As: amy}
	}
	f.export(t, midnight.AddDate(0, 0, -91), midnight) // 剛好 92 天
	apitest.WantError(t, f.API, http.StatusBadRequest, "date_range_too_long", get(main, midnight.AddDate(0, 0, -92), midnight))
	apitest.WantError(t, f.API, http.StatusBadRequest, "date_range_invalid", get(main, midnight, midnight.AddDate(0, 0, -1)))
	missing := get(main, midnight, midnight)
	missing.Path = main + "/sales/export?from=2027-02-30&until=2027-03-01"
	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", missing)
	missing.Path = main + "/sales/export"
	apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", missing)

	onDevice := get(main, midnight, midnight)
	onDevice.As, onDevice.Operator = "", f.operator
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", onDevice)
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", get("/brands/sushi-go/locations/other", midnight, midnight))

	// 店長只能下載被指派的門市。
	f.Subscribe(t, "sushi-go", amy)
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"}})
	const lee = "lee@example.com"
	invitation := apitest.Want[apigen.InvitationToken](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/invitations", As: amy, Body: map[string]any{
		"displayName": "台北店長", "role": "manager", "locations": []string{"taipei"},
	}})
	apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{Method: "POST", Path: "/invitations/accept", As: lee, Body: apigen.InvitationTokenInput{Token: invitation.Token}})
	byLee := func(location string, code int) {
		t.Helper()
		r := get(location, midnight, midnight)
		r.As = lee
		if got := f.Do(t, r).Code; got != code {
			t.Errorf("%s：預期 %d，實際 %d", location, code, got)
		}
	}
	byLee("/brands/sushi-go/locations/taipei", http.StatusOK)
	byLee(main, http.StatusNotFound)

	// 品牌停用後仍然拿得到自己的資料。
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: "/platform/brands/sushi-go/suspension", As: "ops@example.com", PlatformAdmin: true, Body: apigen.SuspensionInput{Suspended: true},
	})
	f.export(t, midnight, midnight)
}
