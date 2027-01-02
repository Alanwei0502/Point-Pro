package takeout_test

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

var (
	exportBrand = apitest.Request{Method: "GET", Path: "/brands/sushi-go/export", As: amy}
	exported    = []string{
		"帳單.csv", "訂單.csv", "線上付款.csv", "現金清點.csv", "訂位.csv", "線上外帶.csv", "候位.csv",
		"菜單.csv", "門市設定.csv", "成員.csv", "操作紀錄.csv",
	}
)

type sheets map[string][]map[string]string

func (s sheets) only(t *testing.T, file string) map[string]string {
	t.Helper()
	if len(s[file]) != 1 {
		t.Fatalf("%s 預期一列，實際 %d 列：%v", file, len(s[file]), s[file])
	}
	return s[file][0]
}

func (s sheets) find(t *testing.T, file, column, value string) map[string]string {
	t.Helper()
	i := slices.IndexFunc(s[file], func(r map[string]string) bool { return r[column] == value })
	if i < 0 {
		t.Fatalf("%s 找不到 %s 是 %q 的那一列：%v", file, column, value, s[file])
	}
	return s[file][i]
}

func wantCells(t *testing.T, row, want map[string]string) {
	t.Helper()
	for column, value := range want {
		if got, ok := row[column]; !ok || got != value {
			t.Errorf("%s 預期 %q，實際 %q：%v", column, value, got, row)
		}
	}
}

func unpack(t *testing.T, raw []byte) (sheets, string) {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("不是完整的 ZIP：%v", err)
	}
	files, readme := sheets{}, ""
	for _, f := range archive.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		text, ok := strings.CutPrefix(string(content), "\ufeff")
		if !ok {
			t.Errorf("%s 開頭沒有 BOM", f.Name)
		}
		if f.Name == "說明.txt" {
			readme = text
			continue
		}
		rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
		if err != nil {
			t.Fatalf("%s：%v", f.Name, err)
		}
		files[f.Name] = []map[string]string{}
		for _, row := range rows[1:] {
			cells := map[string]string{}
			for i, column := range rows[0] {
				cells[column] = row[i]
			}
			files[f.Name] = append(files[f.Name], cells)
		}
	}
	return files, readme
}

func (f openShop) export(t *testing.T) (sheets, string) {
	t.Helper()
	res := f.Do(t, exportBrand)
	if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("預期下載 ZIP，實際 %d %s：%s", res.Code, res.Header().Get("Content-Type"), res.Body)
	}
	return unpack(t, res.Body.Bytes())
}

func (f openShop) exports(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.DB.Admin.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action = 'brand_exported'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f openShop) suspend(t *testing.T) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: "/platform/brands/sushi-go/suspension", As: "ops@example.com", PlatformAdmin: true, Body: apigen.SuspensionInput{Suspended: true},
	})
}

func (f openShop) hold(t *testing.T, table string) pgx.Tx {
	t.Helper()
	tx, err := f.DB.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(t.Context()) })
	if _, err := tx.Exec(t.Context(), "LOCK TABLE "+pgx.Identifier{table}.Sanitize()+" IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	return tx
}

func (f openShop) operator(t *testing.T) string {
	t.Helper()
	pin := apigen.PinCredential{EmployeeNumber: "1", Pin: "274913"}
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", "/brands/sushi-go/pin", pin))
	device := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, manage("POST", main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
	return apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: "/device/operator", Device: device, Body: pin,
	}).Token
}

func TestExportBrand(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	const branch = "/brands/sushi-go/locations/branch"
	f.Subscribe(t, "sushi-go", amy)
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/locations", apigen.Location{Slug: "branch", Name: "分店"}))
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", branch+"/booking-rules", apigen.BookingRulesInput{
		SlotMinutes: 30, DiningMinutes: 90, BookingDays: 30, Hours: weekly("11:00", "20:00"),
	}))
	f.AddTable(t, branch, amy, "1-2", 4)
	table := f.AddTable(t, main, amy, "A1", 4)
	combo := f.item("便當", 200)
	combo.Description = "附湯"
	combo.OptionGroups = []apigen.MenuOptionGroupInput{{Name: "飯量", MinSelect: 1, MaxSelect: 1, Options: []apigen.MenuOptionInput{{Name: "加大", PriceDelta: 20}}}}
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/menu/items", combo))

	f.paid(t, f.pickups(t)[0].At)
	f.reserve(t, branch, chen, 2)
	visit := main + "/visits/" + apitest.Want[apigen.Created](t, f.API, http.StatusCreated,
		manage("POST", main+"/visits", apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{table}})).Id.String()
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", visit+"/orders", apigen.OrderInput{
		RequestId: uuid.New(), ExpectedTotal: 180,
		Items: []apigen.OrderLineInput{{ItemId: f.salmon, OptionIds: []uuid.UUID{}, Quantity: 3, Note: "=去刺"}},
	}))
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", visit+"/checkout", apigen.CheckoutInput{ExpectedTotal: 180, Method: apigen.CheckoutInputMethodCash}))
	count := manage("POST", main+"/cash-counts", apigen.CashCountInput{Counted: 170})
	count.As, count.Operator = "", f.operator(t)
	apitest.Want[any](t, f.API, http.StatusCreated, count)

	files, readme := f.export(t)
	t.Run("每一類資料一個檔案，另外附一份說明", func(t *testing.T) {
		if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, slices.Sorted(slices.Values(exported))) {
			t.Errorf("檔案不正確：%v", got)
		}
		for _, name := range exported {
			if !strings.Contains(readme, name) {
				t.Errorf("說明沒有提到 %s", name)
			}
		}
	})

	dineIn := files.find(t, "帳單.csv", "桌號或外帶", "內用 A1")
	takeout := files.find(t, "帳單.csv", "付款方式", "LINE Pay")
	t.Run("帳單、訂單與付款可以用對照編號連起來", func(t *testing.T) {
		wantCells(t, dineIn, map[string]string{"門市": "總店", "總額": "180", "付款方式": "現金"})
		wantCells(t, takeout, map[string]string{"門市": "總店", "總額": "120"})
		if dineIn["對照編號"] == "" || takeout["對照編號"] == "" || dineIn["對照編號"] == takeout["對照編號"] {
			t.Fatalf("每張帳單要有自己的對照編號：%v、%v", dineIn, takeout)
		}
		wantCells(t, files.find(t, "訂單.csv", "對照編號", dineIn["對照編號"]), map[string]string{
			"門市": "總店", "桌號或外帶": "內用 A1", "餐點": "鮭魚", "單價": "60", "數量": "3", "取消數量": "0", "備註": "'=去刺",
		})
		wantCells(t, files.find(t, "訂單.csv", "對照編號", takeout["對照編號"]), map[string]string{
			"稱呼": "陳小姐", "餐點": "鮭魚", "數量": "2", "備註": "不要芥末",
		})
		payment := files.only(t, "線上付款.csv")
		wantCells(t, payment, map[string]string{"對照編號": takeout["對照編號"], "金額": "120", "狀態": "已付款"})
		if number, ok := strings.CutPrefix(payment["交易編號"], "'"); !ok || len(number) < 16 {
			t.Errorf("交易編號要當成文字，不然 Excel 會把後面幾位變成 0：%q", payment["交易編號"])
		}
		wantCells(t, files.only(t, "線上外帶.csv"), map[string]string{
			"對照編號": takeout["對照編號"], "稱呼": "陳小姐", "電話": "0912-345-678", "金額": "120",
		})
	})

	t.Run("其他檔案", func(t *testing.T) {
		wantCells(t, files.only(t, "訂位.csv"), map[string]string{
			"門市": "分店", "桌號": "'1-2", "人數": "2", "姓名": "陳小姐", "Email": "guest@example.com", "備註": "對花生過敏", "狀態": "等待中",
		})
		wantCells(t, files.only(t, "現金清點.csv"), map[string]string{"門市": "總店", "應有": "180", "實際": "170", "差額": "-10"})
		wantCells(t, files.find(t, "菜單.csv", "名稱", "便當"), map[string]string{"分類": "壽司", "類別": "餐點", "價格": "200", "說明": "附湯"})
		wantCells(t, files.find(t, "菜單.csv", "名稱", "加大"), map[string]string{"餐點": "便當", "類別": "選項", "群組": "飯量", "價格": "20"})
		wantCells(t, files.find(t, "門市設定.csv", "項目", "A1"), map[string]string{"門市": "總店", "種類": "桌位", "內容": "4 人"})
		wantCells(t, files.find(t, "門市設定.csv", "種類", "營業時間"), map[string]string{"項目": "星期一", "內容": "11:00 到 20:00"})
		wantCells(t, files.only(t, "成員.csv"), map[string]string{"名稱": "Owner", "角色": "管理者", "門市": "全部"})
		wantCells(t, files.find(t, "操作紀錄.csv", "操作", "清點現金"), map[string]string{"操作的人": "Owner"})
		wantCells(t, files.find(t, "操作紀錄.csv", "操作", "下載全部資料"), map[string]string{"操作的人": "Owner"})
	})

	t.Run("沒有密碼類的資料與顧客的連結", func(t *testing.T) {
		raw := f.Do(t, exportBrand).Body.Bytes()
		all, _ := unpack(t, raw)
		for name, rows := range all {
			for _, row := range rows {
				for column := range row {
					for _, banned := range []string{"PIN", "密鑰", "憑證", "連結"} {
						if strings.Contains(column, banned) {
							t.Errorf("%s 不應該有 %s", name, column)
						}
					}
				}
			}
		}
	})

	t.Run("清除過的個資是空白", func(t *testing.T) {
		f.past(t)
		f.exec(t, "UPDATE orders SET awaiting_pickup = false")
		f.erased(t, chen, 1, 1)
		files, _ := f.export(t)
		wantCells(t, files.only(t, "訂位.csv"), map[string]string{"姓名": "", "電話": "", "Email": "", "備註": ""})
		wantCells(t, files.only(t, "線上外帶.csv"), map[string]string{"稱呼": "", "電話": ""})
		wantCells(t, files.find(t, "訂單.csv", "對照編號", takeout["對照編號"]), map[string]string{"稱呼": "", "備註": "", "餐點": "鮭魚"})
	})

	t.Run("超過一季的帳單也在，和其他檔案一樣由舊到新", func(t *testing.T) {
		f.exec(t, "UPDATE bills SET sold_at = sold_at - interval '400 days', paid_at = paid_at - interval '400 days' WHERE method = 'cash'")
		f.exec(t, "UPDATE orders SET created_at = created_at - interval '400 days' WHERE visit_id IS NOT NULL")
		files, _ := f.export(t)
		if len(files["帳單.csv"]) != 2 || files["帳單.csv"][0]["付款方式"] != "現金" {
			t.Errorf("預期兩張帳單，舊的在前面：%v", files["帳單.csv"])
		}
		if len(files["訂單.csv"]) != 2 || files["訂單.csv"][0]["數量"] != "3" {
			t.Errorf("預期兩道餐點，舊的在前面：%v", files["訂單.csv"])
		}
	})
}

func TestExportEmptyBrand(t *testing.T) {
	t.Parallel()
	f := openShop{fixture: fixture{apitest.New(t)}}
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", "/brands", apigen.NewBrand{
		Slug: "sushi-go", Name: "壽司購", DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
	}))
	files, _ := f.export(t)
	for _, name := range exported {
		rows, ok := files[name]
		if !ok {
			t.Errorf("少了 %s", name)
		}
		if len(rows) != 0 && !slices.Contains([]string{"門市設定.csv", "成員.csv", "操作紀錄.csv"}, name) {
			t.Errorf("%s 應該只有標題：%v", name, rows)
		}
	}
}

func TestExportAccess(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: ben, Body: apigen.NewBrand{
		Slug: "ben-shop", Name: "小班的店", DisplayName: "Ben", Location: apigen.Location{Slug: "main", Name: "小班本店"},
	}})

	t.Run("別的品牌的資料不會出現", func(t *testing.T) {
		files, readme := f.export(t)
		for name, rows := range files {
			for _, row := range rows {
				for _, cell := range row {
					if strings.Contains(cell, "小班") || strings.Contains(cell, "Ben") {
						t.Errorf("%s 出現別的品牌：%v", name, row)
					}
				}
			}
		}
		if strings.Contains(readme, "小班") {
			t.Error("說明出現別的品牌")
		}
	})

	t.Run("管理者以外的人不能下載，也不留紀錄", func(t *testing.T) {
		before := f.exports(t)
		invitation := apitest.Want[apigen.InvitationToken](t, f.API, http.StatusCreated, manage("POST", "/brands/sushi-go/invitations", map[string]any{
			"displayName": "店長", "role": "manager", "locations": []string{"main"},
		}))
		const lee = "lee@example.com"
		apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{Method: "POST", Path: "/invitations/accept", As: lee, Body: apigen.InvitationTokenInput{Token: invitation.Token}})
		by := func(who string) apitest.Request {
			r := exportBrand
			r.As = who
			return r
		}
		apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", by(lee))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", by(ben))
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", by(""))
		if after := f.exports(t); after != before {
			t.Errorf("被拒絕的不應該留下紀錄：原本 %d 筆，現在 %d 筆", before, after)
		}
	})

	t.Run("品牌停用時管理者仍然可以下載，也會留下紀錄", func(t *testing.T) {
		before := f.exports(t)
		f.suspend(t)
		f.export(t)
		if after := f.exports(t); after != before+1 {
			t.Errorf("停用時也要留下一筆紀錄：原本 %d 筆，現在 %d 筆", before, after)
		}
	})
}

func TestExportWhileDownloading(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	f.AddTable(t, main, amy, "A1", 4)
	f.reserve(t, main, chen, 2)

	t.Run("同一時間只能下載一份，內容是開始下載時的資料", func(t *testing.T) {
		lock := f.hold(t, "reservations")
		res := f.Stream(t, exportBrand)
		defer func() { _ = res.Body.Close() }()
		f.WaitUntilBlocked(t, nil)

		apitest.WantError(t, f.API, http.StatusConflict, "export_in_progress", exportBrand)
		if _, err := lock.Exec(t.Context(), "UPDATE reservations SET guest_name = '後來才改的'"); err != nil {
			t.Fatal(err)
		}
		if err := lock.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		files, _ := unpack(t, raw)
		if name := files.only(t, "訂位.csv")["姓名"]; name != "陳小姐" {
			t.Errorf("所有檔案要是同一個時間點的資料，實際看到 %q", name)
		}
		f.export(t)
	})

	t.Run("產生到一半失敗時中斷連線，之後可以重新下載", func(t *testing.T) {
		lock := f.hold(t, "reservations")
		res := f.Stream(t, exportBrand)
		defer func() { _ = res.Body.Close() }()
		if _, err := io.ReadAll(res.Body); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("瀏覽器要知道沒有下載完，實際 %v", err)
		}
		if err := lock.Rollback(t.Context()); err != nil {
			t.Fatal(err)
		}
		f.export(t)
	})
}

func TestEveryTableIsExportedOrExcused(t *testing.T) {
	t.Parallel()
	f := apitest.New(t)
	decided := map[string]string{
		"bills": "帳單.csv", "bill_shares": "帳單.csv", "orders": "訂單.csv", "order_items": "訂單.csv", "line_payments": "線上付款.csv",
		"cash_counts": "現金清點.csv", "reservations": "訂位.csv", "online_takeouts": "線上外帶.csv", "waitlist_entries": "候位.csv",
		"menu_categories": "菜單.csv", "menu_items": "菜單.csv", "option_groups": "菜單.csv", "options": "菜單.csv",
		"set_groups": "菜單.csv", "set_choices": "菜單.csv", "option_group_presets": "菜單.csv", "stations": "菜單.csv",
		"locations": "門市設定.csv", "opening_hours": "門市設定.csv", "dining_tables": "門市設定.csv", "discounts": "門市設定.csv",
		"custom_payment_methods": "門市設定.csv", "printers": "門市設定.csv", "station_printers": "門市設定.csv", "location_menu_items": "門市設定.csv",
		"members": "成員.csv", "member_locations": "成員.csv", "audit_logs": "操作紀錄.csv",

		"table_holds":          "桌號已經寫在帳單、訂單與訂位",
		"visits":               "桌號與對照編號已經寫在帳單與訂單",
		"offline_records":      "帳單已經標示離線收銀",
		"bill_share_items":     "拆帳的金額已經在帳單",
		"invitations":          "還沒加入的邀請，7 天就失效",
		"invitation_locations": "還沒加入的邀請，7 天就失效",
		"floor_fixtures":       "只用來在座位圖上認方向",
		"staff_calls":          "只在用餐時有用",
		"print_jobs":           "印完就清掉",
		"devices":              "憑證",
		"visit_tokens":         "顧客的連結",
		"line_pay_accounts":    "密鑰",
		"subscriptions":        "我們和店家的訂閱，不是店家的營業資料",
	}
	rows, err := f.DB.Admin.Query(t.Context(), `
		SELECT c.relname FROM pg_class c
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'brand_id' AND NOT a.attisdropped
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		if decided[table] == "" {
			t.Errorf("%s 沒有決定要不要匯出：加進 internal/export，或在這裡寫下不匯出的原因", table)
		}
	}
	if len(tables) != len(decided) {
		t.Errorf("有 %d 張資料表，這裡列了 %d 張", len(tables), len(decided))
	}
}
