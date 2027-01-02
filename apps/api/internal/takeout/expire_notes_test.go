package takeout_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/reservation"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/265。程式在 internal/reservation；
// 測試放在這裡，因為準備線上外帶要用這個 package 的工具。

// noted 留下三張有備註的訂單：店員點的、線上付清後取消的、線上沒有付款的。回傳後兩張的連結。
func (f openShop) noted(t *testing.T) (cancelled, unpaid string) {
	t.Helper()
	apitest.Want[apigen.Created](t, f.API, http.StatusCreated, manage("POST", main+"/orders", apigen.TakeoutOrderInput{
		RequestId: uuid.New(), CustomerName: "林先生", ExpectedTotal: 60,
		Items: []apigen.OrderLineInput{{ItemId: f.salmon, OptionIds: []uuid.UUID{}, Quantity: 1, Note: "不要芥末"}},
	}))

	at := f.pickups(t)[1].At
	cancelled = f.place(t, at)
	payment, _ := f.authorize(t, cancelled)
	f.start(t) // 付清時就印廚房單
	f.confirm(t, payment, apigen.Paid)
	orders := f.orders(t)
	online := slices.IndexFunc(orders, func(o apigen.Order) bool { return o.CustomerName != nil && *o.CustomerName == "陳小姐" })
	if online < 0 {
		t.Fatalf("付清的外帶要在待出餐：%+v", orders)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, cancel(orders[online].Id, "陳小姐來電取消"))

	return cancelled, f.place(t, at)
}

// personal 是每個地方有幾筆留著備註、原因或稱呼。
func (f openShop) personal(t *testing.T) map[string]int {
	t.Helper()
	found := map[string]int{}
	for name, sql := range map[string]string{
		"訂單的品項":    "SELECT count(*) FROM order_items WHERE note LIKE '%芥末%'",
		"線上外帶的內容":  "SELECT count(*) FROM online_takeouts WHERE request::text LIKE '%芥末%'",
		"線上外帶的報價":  "SELECT count(*) FROM online_takeouts WHERE quote::text LIKE '%芥末%'",
		"線上外帶的原因":  "SELECT count(*) FROM online_takeouts WHERE cancel_reason LIKE '%陳小姐%'",
		"操作紀錄的原因":  "SELECT count(*) FROM audit_logs WHERE detail::text LIKE '%陳小姐%'",
		"沒有印出來的單子": "SELECT count(*) FROM print_jobs WHERE content::text LIKE '%芥末%'",
	} {
		var n int
		if err := f.DB.Admin.QueryRow(t.Context(), sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		found[name] = n
	}
	return found
}

// age 讓目前所有的紀錄都再早一段時間。
func (f openShop) age(t *testing.T, by string) {
	t.Helper()
	for _, table := range []string{"orders", "online_takeouts", "audit_logs", "print_jobs"} {
		f.exec(t, "UPDATE "+table+" SET created_at = created_at - $1::text::interval", by)
	}
}

func TestNotesExpire(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	f.kitchen(t)

	cancelled, unpaid := f.noted(t)
	each := f.personal(t)
	for where, n := range each {
		if n == 0 {
			t.Fatalf("%s應該有備註或原因，不然測不到有沒有清除", where)
		}
	}
	f.age(t, "1 month 2 days")
	f.noted(t)
	f.age(t, "11 months") // 先前的滿 12 個月，後來的還沒有
	bills := f.bills(t)

	n, err := reservation.Anonymize(t.Context(), f.DB.App, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if n.OrderNotes != int64(each["訂單的品項"]) || n.OnlineTakeouts != 2 {
		t.Errorf("清除的筆數不正確：%+v", n)
	}
	if left := f.personal(t); !maps.Equal(left, each) {
		t.Errorf("滿 12 個月的全部清空，還沒滿的全部保留。預期 %v，實際 %v", each, left)
	}

	after := f.bills(t)
	if len(after.Bills) != len(bills.Bills) || len(bills.Bills) != 2 {
		t.Fatalf("帳單要留著：原本 %d 張，剩下 %d 張", len(bills.Bills), len(after.Bills))
	}
	for i := range bills.Bills {
		if after.Bills[i].Total != bills.Bills[i].Total {
			t.Errorf("帳單的金額不能變：%d 變成 %d", bills.Bills[i].Total, after.Bills[i].Total)
		}
	}
	if got := f.lookup(t, cancelled, apigen.ShopCancelled); got.CancelReason != "" || len(got.Items) != 1 || got.Items[0].Note != "" {
		t.Errorf("舊的連結仍然看得到點了什麼，沒有原因與備註：%+v", got)
	}
	f.expire(t)
	f.lookup(t, unpaid, apigen.Expired)

	var reasons []string
	for _, l := range apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, manage("GET", "/brands/sushi-go/audit-logs", nil)) {
		if l.Action == "takeout_cancelled" {
			if l.Detail["order"] == "" || l.Detail["total"] != "120" {
				t.Errorf("仍然要看得出取消了哪一張、退款多少：%+v", l)
			}
			reasons = append(reasons, l.Detail["reason"])
		}
	}
	slices.Sort(reasons)
	if !slices.Equal(reasons, []string{"", "陳小姐來電取消"}) {
		t.Errorf("取消的紀錄都要留著，只清空滿 12 個月的原因：%q", reasons)
	}

	if again, err := reservation.Anonymize(t.Context(), f.DB.App, time.Now()); err != nil || again != (reservation.Anonymized{}) {
		t.Errorf("第二次執行不會再處理同一筆：%+v %v", again, err)
	}
}

// 就算程式算錯時間，資料庫的函式也會拒絕。
func TestNotesTooRecent(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)
	for _, function := range []string{"anonymize_order_notes", "anonymize_online_takeouts"} {
		if _, err := f.DB.App.Exec(t.Context(), "SELECT "+function+"(now() - interval '29 days')"); err == nil || !strings.Contains(err.Error(), "too recent") {
			t.Errorf("%s 應該拒絕清除未滿 30 天的資料：%v", function, err)
		}
	}
}
