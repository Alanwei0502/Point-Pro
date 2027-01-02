package takeout_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/219。

const (
	amy  = "amy@example.com"
	ben  = "ben@example.com"
	main = "/brands/sushi-go/locations/main"
	shop = "/shops/sushi-go/locations/main/takeout"
)

type fixture struct{ *apitest.API }

// setup 建立一家每天 11:00 到 20:00 營業的門市，當地時間現在是中午 12 點多。
func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{apitest.New(t)}
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: amy, Body: apigen.NewBrand{
		Slug: "sushi-go", Name: "壽司購", DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
	}})
	f.open(t, "11:00", "20:00")
	// 換成現在是中午的時區，測試才不會因為執行的時間而不同。Etc 的正負號和一般的相反。
	zone := fmt.Sprintf("Etc/GMT%+d", time.Now().UTC().Hour()-12)
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE locations SET timezone = $1", zone); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) open(t *testing.T, opens, closes string) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: main + "/booking-rules", As: amy, Body: apigen.BookingRulesInput{
		SlotMinutes: 30, DiningMinutes: 90, BookingDays: 30, Hours: weekly(opens, closes),
	}})
}

// weekly 是每天都一樣的營業時間。
func weekly(opens, closes string) []apigen.OpeningHours {
	hours := []apigen.OpeningHours{}
	for d := range 7 {
		hours = append(hours, apigen.OpeningHours{Weekday: d, OpensAt: opens, ClosesAt: closes})
	}
	return hours
}

func (f fixture) setLinePay(t *testing.T) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "PUT", Path: main + "/line-pay", As: amy, Body: apigen.LinePayInput{ChannelId: "1650000001", ChannelSecret: "secret"},
	})
}

func setting(enabled bool, lead, perTime int) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/takeout", As: amy, Body: apigen.TakeoutSetting{Enabled: enabled, LeadMinutes: lead, PerTime: perTime}}
}

var times = apitest.Request{Method: "GET", Path: shop}

func TestTakeoutSetting(t *testing.T) {
	t.Parallel()
	f := setup(t)
	get := apitest.Request{Method: "GET", Path: main + "/takeout", As: amy}
	if s := apitest.Want[apigen.TakeoutSetting](t, f.API, http.StatusOK, get); s.Enabled || s.LeadMinutes != 30 || s.PerTime != 5 {
		t.Errorf("預設不開放、準備 30 分鐘、每個時間 5 張：%+v", s)
	}
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", times)

	// 一律先付款，沒有 LINE Pay 就收不到錢。可以先改其他設定。
	apitest.WantError(t, f.API, http.StatusConflict, "line_pay_required", setting(true, 45, 3))
	apitest.Want[any](t, f.API, http.StatusNoContent, setting(false, 45, 3))
	f.setLinePay(t)
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", times)
	apitest.Want[any](t, f.API, http.StatusNoContent, setting(true, 45, 3))
	if s := apitest.Want[apigen.TakeoutSetting](t, f.API, http.StatusOK, get); !s.Enabled || s.LeadMinutes != 45 || s.PerTime != 3 {
		t.Errorf("應該存下設定：%+v", s)
	}
	apitest.Want[apigen.TakeoutTimes](t, f.API, http.StatusOK, times)

	for _, bad := range []apitest.Request{setting(true, 4, 5), setting(true, 181, 5), setting(true, 30, 0), setting(true, 30, 100)} {
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", bad)
	}
	other := setting(true, 30, 5)
	other.As = ben
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", other)

	// 門市清單上的入口跟著開關。
	offered := func(want bool) {
		t.Helper()
		got := apitest.Want[apigen.Shop](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/shops/sushi-go"}).Locations
		if len(got) != 1 || got[0].Takeout != want {
			t.Errorf("門市清單的外帶入口應該是 %v：%+v", want, got)
		}
	}
	offered(true)

	// 移除 LINE Pay 之後顧客就看不到了；重新設定就恢復。
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/line-pay", As: amy})
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", times)
	offered(false)
	f.setLinePay(t)
	apitest.Want[apigen.TakeoutTimes](t, f.API, http.StatusOK, times)
}

func TestTakeoutTimes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.setLinePay(t)
	apitest.Want[any](t, f.API, http.StatusNoContent, setting(true, 60, 5))

	now := time.Now()
	got := apitest.Want[apigen.TakeoutTimes](t, f.API, http.StatusOK, times)
	if got.BrandName != "壽司購" || got.LocationName != "總店" || len(got.Times) == 0 {
		t.Fatalf("應該有今天的取餐時間：%+v", got)
	}
	zone, err := time.LoadLocation(got.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	if first := got.Times[0].At; first.Before(now.Add(time.Hour)) || first.After(now.Add(76*time.Minute)) {
		t.Errorf("最早應該是一小時後的下一個整格：現在 %v，最早 %v", now.In(zone), first.In(zone))
	}
	if last := got.Times[len(got.Times)-1].At.In(zone).Format("15:04"); last != "20:00" {
		t.Errorf("最晚應該是打烊的時候：%v", last)
	}

	f.open(t, "08:00", "12:00")
	if got := apitest.Want[apigen.TakeoutTimes](t, f.API, http.StatusOK, times); len(got.Times) != 0 {
		t.Errorf("今天已經打烊，不應該有取餐時間：%v", got.Times)
	}
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: "/shops/sushi-go/locations/nowhere/takeout"})
}
