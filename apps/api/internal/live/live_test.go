package live_test

import (
	"bufio"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

const (
	amy   = "amy@example.com" // sushi-go 的管理者
	ben   = "ben@example.com" // 另一個品牌的管理者
	brand = "/brands/sushi-go"
)

// watch 開啟連線，回傳收到的事件名稱。
func watch(t *testing.T, api *apitest.API, location string) <-chan string {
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
