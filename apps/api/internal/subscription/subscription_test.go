package subscription_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

const (
	amy   = "amy@example.com" // sushi-go 的管理者
	ben   = "ben@example.com" // ben-shop 的管理者
	brand = "/brands/sushi-go"
)

type fixture struct{ *apitest.API }

func setup(t *testing.T) fixture {
	t.Helper()
	t.Parallel()
	f := fixture{apitest.New(t)}
	for owner, slug := range map[string]string{amy: "sushi-go", ben: "ben-shop"} {
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: owner, Body: apigen.NewBrand{
			Slug: slug, Name: slug, DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
		}})
	}
	return f
}

func (f fixture) current(t *testing.T) apigen.Subscription {
	t.Helper()
	return apitest.Want[apigen.Subscription](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: brand + "/subscription", As: amy})
}

func (f fixture) wantPlan(t *testing.T, when string, plan apigen.Plan) {
	t.Helper()
	if s := f.current(t); s.Plan != plan {
		t.Errorf("%s應該是 %s：%+v", when, plan, s)
	}
}

func addLocation(slug string) apitest.Request {
	return apitest.Request{Method: "POST", Path: brand + "/locations", As: amy, Body: apigen.Location{Slug: slug, Name: slug}}
}

func post(path, as string) apitest.Request {
	return apitest.Request{Method: "POST", Path: brand + "/subscription/" + path, As: as}
}

func TestSubscriptionLifecycle(t *testing.T) {
	f := setup(t)

	if s := f.current(t); s.Plan != apigen.Free || s.Locations != 1 || s.LocationLimit != 1 || s.Manageable {
		t.Fatalf("新的品牌應該是免費方案：%+v", s)
	}
	apitest.WantError(t, f.API, http.StatusConflict, "location_limit_reached", addLocation("taipei"))
	apitest.WantError(t, f.API, http.StatusConflict, "not_subscribed", post("portal", amy))

	customer := f.Subscribe(t, "sushi-go", amy)
	if s := f.current(t); s.Plan != apigen.Pro || s.LocationLimit != s.ProLocationLimit || s.RenewsAt == nil || s.EndsAt != nil || !s.Manageable {
		t.Fatalf("付款後應該是付費方案：%+v", s)
	}
	apitest.Want[any](t, f.API, http.StatusCreated, addLocation("taipei"))
	apitest.WantError(t, f.API, http.StatusConflict, "already_subscribed", post("checkout", amy))
	apitest.Want[apigen.StripePage](t, f.API, http.StatusCreated, post("portal", amy))

	f.Stripe.Set(customer, "active", true)
	if s := f.current(t); s.Plan != apigen.Pro || s.EndsAt == nil || s.RenewsAt != nil {
		t.Errorf("取消後可以用到這一期結束：%+v", s)
	}
	f.Stripe.Set(customer, "past_due", false)
	if s := f.current(t); s.Plan != apigen.Pro || !s.PaymentFailed {
		t.Errorf("扣款失敗、還在重試時不應該中斷：%+v", s)
	}
	f.Stripe.Set(customer, "canceled", false)
	if s := f.current(t); s.Plan != apigen.Free || s.PaymentFailed || s.RenewsAt != nil || s.Locations != 2 {
		t.Errorf("結束後回到免費方案，門市要保留：%+v", s)
	}
	// 已經有的門市照常使用，只是不能再新增。
	apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: brand + "/locations/taipei/orders", As: amy})
	apitest.WantError(t, f.API, http.StatusConflict, "location_limit_reached", addLocation("tainan"))

	// 可以重新訂閱，沿用同一個 Stripe 客戶。
	if again := f.Subscribe(t, "sushi-go", amy); again != customer {
		t.Errorf("應該沿用客戶 %s，收到 %s", customer, again)
	}
	f.wantPlan(t, "重新訂閱後", apigen.Pro)

	var actions []string
	for _, l := range apitest.Want[[]apigen.AuditLog](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: brand + "/audit-logs", As: amy}) {
		if l.Actor == "Stripe" {
			actions = append(actions, l.Action)
		}
	}
	if got := strings.Join(actions, " "); got != "plan_upgraded plan_downgraded plan_upgraded" {
		t.Errorf("稽核紀錄只記方案的改變：%s", got)
	}
}

func TestEvents(t *testing.T) {
	f := setup(t)
	customer := f.Subscribe(t, "sushi-go", amy)

	// 不照順序又重複的通知，最後的結果仍然正確。
	f.Stripe.HoldEvents()
	f.Stripe.Set(customer, "past_due", false)
	f.Stripe.Set(customer, "canceled", false)
	f.wantPlan(t, "還沒收到通知時", apigen.Pro)
	f.Stripe.ReleaseEvents()
	f.wantPlan(t, "收到通知後", apigen.Free)

	// 通知遺失時，再按訂閱會直接向 Stripe 確認，不會重複收費。
	f.Stripe.HoldEvents()
	f.Stripe.Subscribe(customer)
	f.wantPlan(t, "通知遺失時", apigen.Free)
	apitest.WantError(t, f.API, http.StatusConflict, "already_subscribed", post("checkout", amy))
	f.wantPlan(t, "向 Stripe 確認後", apigen.Pro)
	f.Stripe.ReleaseEvents()

	// 比較早開始、但比較晚完成的查詢，不能蓋掉新的結果。
	f.Stripe.AfterNextList(func() { f.Stripe.Set(customer, "canceled", false) })
	f.Stripe.Set(customer, "active", false)
	f.wantPlan(t, "比較慢的舊查詢完成後", apigen.Free)

	// 別的品牌不受影響，不認識的客戶也不會出錯。
	f.Stripe.Subscribe("cus_unknown")
	other := apitest.Want[apigen.Subscription](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/ben-shop/subscription", As: ben})
	if other.Plan != apigen.Free {
		t.Errorf("別的品牌不應該改變：%+v", other)
	}
}

func TestSubscriptionAccess(t *testing.T) {
	f := setup(t)

	for _, r := range []apitest.Request{{Method: "GET", Path: brand + "/subscription"}, post("checkout", ""), post("portal", "")} {
		for as, want := range map[string]int{"": http.StatusUnauthorized, ben: http.StatusNotFound} {
			r.As = as
			if got := f.Do(t, r).Code; got != want {
				t.Errorf("%s %s（%q）：預期 %d，實際 %d", r.Method, r.Path, as, want, got)
			}
		}
	}
	_, err := f.DB.Admin.Exec(t.Context(), `
		INSERT INTO members (brand_id, cognito_sub, role, display_name)
		SELECT m.brand_id, (SELECT cognito_sub FROM members WHERE brand_id <> m.brand_id), 'manager', 'Ben'
		FROM members m JOIN brands b ON b.id = m.brand_id WHERE b.slug = 'sushi-go'`)
	if err != nil {
		t.Fatal(err)
	}
	apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", post("checkout", ben))

	// 停用的品牌不能訂閱，但已經有的訂閱可以取消，Stripe 的通知也照常處理。
	customer := f.Subscribe(t, "sushi-go", amy)
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE brands SET suspended_at = now() WHERE slug = 'sushi-go'"); err != nil {
		t.Fatal(err)
	}
	apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", post("checkout", amy))
	apitest.Want[apigen.StripePage](t, f.API, http.StatusCreated, post("portal", amy))
	f.Stripe.Set(customer, "canceled", false)
	f.wantPlan(t, "停用期間取消後", apigen.Free)
}

func TestWebhookRejectsForgery(t *testing.T) {
	t.Parallel()
	api := apitest.WithoutDB(t)
	for _, signature := range []string{"", "t=1,v1=abc"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhooks/stripe", strings.NewReader(`{"type":"customer.subscription.updated"}`))
		req.Header.Set("Stripe-Signature", signature)
		if rec := api.Serve(req); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_signature") {
			t.Errorf("簽章 %q 應該被拒絕：%d %s", signature, rec.Code, rec.Body)
		}
	}
}

func TestConcurrentLocations(t *testing.T) {
	f := setup(t)
	f.Subscribe(t, "sushi-go", amy)
	limit := f.current(t).LocationLimit
	for i := range limit - 2 {
		apitest.Want[any](t, f.API, http.StatusCreated, addLocation("shop-"+strconv.Itoa(i)))
	}
	// 只剩一個名額，同時新增五家只有一家成功。
	codes := make([]int, 5)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = f.Do(t, addLocation("last-"+strconv.Itoa(i))).Code })
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			created++
		} else if c != http.StatusConflict {
			t.Errorf("非預期的狀態碼 %d", c)
		}
	}
	if created != 1 || f.current(t).Locations != limit {
		t.Errorf("應該只有一家成功，成功 %d 家", created)
	}
}
