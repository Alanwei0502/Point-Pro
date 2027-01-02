package printer_test

import (
	"bytes"
	"image/png"
	"net/http"
	"path"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devprinter"
)

const (
	amy      = "amy@example.com" // sushi-go 的管理者
	bob      = "bob@example.com" // 另一個品牌的管理者
	main     = "/brands/sushi-go/locations/main"
	printers = main + "/printers"
)

type fixture struct {
	*apitest.API
	t      *testing.T
	device string
}

func setUp(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{API: apitest.New(t), t: t}
	for slug, admin := range map[string]string{"sushi-go": amy, "ramen-go": bob} {
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: admin, Body: apigen.NewBrand{
			Slug: slug, Name: "x", DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
		}})
	}
	f.device = apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, as("POST", main+"/devices", apigen.DeviceInput{Name: "櫃台"})).Token
	return f
}

func as(method, path string, body any) apitest.Request {
	return apitest.Request{Method: method, Path: path, As: amy, Body: body}
}

// add 新增出單機，回傳它的 ID 與連到伺服器的模擬出單機。
func (f *fixture) add(admin, location, name string) (uuid.UUID, *devprinter.Printer) {
	f.t.Helper()
	address := apitest.Want[apigen.PrinterAddress](f.t, f.API, http.StatusCreated, apitest.Request{
		Method: "POST", Path: location + "/printers", As: admin, Body: apigen.NewPrinter{Name: name},
	})
	list := apitest.Want[[]apigen.Printer](f.t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: location + "/printers", As: admin})
	return list[len(list)-1].Id, devprinter.New(f.URL + "/printers/" + path.Base(address.Url))
}

func (f *fixture) test(id uuid.UUID) {
	f.t.Helper()
	apitest.Want[any](f.t, f.API, http.StatusNoContent, as("POST", printers+"/"+id.String()+"/test", nil))
}

func (f *fixture) substitute(broken uuid.UUID, by *uuid.UUID) apitest.Request {
	return as("PUT", printers+"/"+broken.String(), apigen.PrinterInput{Name: "廚房", SubstituteId: by})
}

// poll 讓出單機詢問到沒有工作為止，回傳印了幾張。
func (f *fixture) poll(p *devprinter.Printer) int {
	f.t.Helper()
	for n := 0; ; n++ {
		worked, err := p.Poll(f.t.Context())
		if err != nil {
			f.t.Fatal(err)
		}
		if !worked {
			return n
		}
		if n > 20 {
			f.t.Fatal("一直拿到工作，沒有停下來")
		}
	}
}

func (f *fixture) statuses() map[string]apigen.PrinterStatus {
	f.t.Helper()
	got := map[string]apigen.PrinterStatus{}
	for _, p := range apitest.Want[apigen.DeviceInfo](f.t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: f.device}).Printers {
		got[p.Name] = p.Status
	}
	return got
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.DB.Admin.Exec(f.t.Context(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func TestPrinters(t *testing.T) {
	t.Parallel()

	t.Run("設定：只有店長以上，網址只顯示一次，移除後立刻失效", func(t *testing.T) {
		t.Parallel()
		f := setUp(t)
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{
			Method: "POST", Path: printers, Device: f.device, Body: apigen.NewPrinter{Name: "x"},
		})
		if got := f.Do(t, apitest.Request{Method: "POST", Path: printers, As: bob, Body: apigen.NewPrinter{Name: "x"}}).Code; got < 400 {
			t.Errorf("別的品牌的管理者不能新增，實際 %d", got)
		}

		id, p := f.add(amy, main, "廚房")
		if rec := f.Do(t, as("GET", printers, nil)); bytes.Contains(rec.Body.Bytes(), []byte(path.Base(p.URL))) {
			t.Error("之後的查詢不應該再看得到網址")
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, as("PUT", printers+"/"+id.String(), apigen.PrinterInput{Name: " 熱食區 "}))
		if got := apitest.Want[[]apigen.Printer](t, f.API, http.StatusOK, as("GET", printers, nil)); len(got) != 1 || got[0].Name != "熱食區" {
			t.Errorf("預期改名成熱食區，實際 %+v", got)
		}

		f.test(id)
		apitest.Want[any](t, f.API, http.StatusNoContent, as("DELETE", printers+"/"+id.String(), nil))
		for _, method := range []string{"POST", "GET", "DELETE"} {
			if got := f.Do(t, apitest.Request{Method: method, Path: "/printers/" + path.Base(p.URL), Body: map[string]any{"statusCode": "200"}}).Code; got != http.StatusUnauthorized {
				t.Errorf("移除後 %s 預期 401，實際 %d", method, got)
			}
		}
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", as("POST", printers+"/"+id.String()+"/test", nil))
		if got := f.Do(t, apitest.Request{Method: "POST", Path: "/printers/nonsense", Body: map[string]any{}}).Code; got != http.StatusUnauthorized {
			t.Errorf("不存在的網址預期 401，實際 %d", got)
		}
	})

	t.Run("取單：印完就不再給，沒有回報就再給同一件", func(t *testing.T) {
		t.Parallel()
		f := setUp(t)
		id, p := f.add(amy, main, "廚房")
		if got := f.poll(p); got != 0 {
			t.Errorf("沒有工作時印了 %d 張", got)
		}
		f.test(id)
		p.LoseNextConfirmation()
		if got := f.poll(p); got != 2 {
			t.Fatalf("第一次沒有回報，預期一共印 2 張，實際 %d", got)
		}
		pages := p.Printed()
		if pages[0].Token != pages[1].Token || !bytes.Equal(pages[0].Image, pages[1].Image) {
			t.Error("重複印的應該是同一件，編號也相同")
		}
		if _, err := png.Decode(bytes.NewReader(pages[0].Image)); err != nil {
			t.Errorf("收到的不是 PNG：%v", err)
		}
		if got := pages[0].Header.Get("X-Star-Cut"); got != "partial; feed=true" {
			t.Errorf("沒有切紙：%q", got)
		}
		if got := f.poll(p); got != 0 {
			t.Errorf("印完之後又印了 %d 張", got)
		}
	})

	t.Run("取單：依加入的順序", func(t *testing.T) {
		t.Parallel()
		f := setUp(t)
		id, p := f.add(amy, main, "廚房")
		for range 3 {
			f.test(id)
		}
		f.poll(p)
		var tokens []string
		for _, page := range p.Printed() {
			tokens = append(tokens, page.Token)
		}
		if len(tokens) != 3 || !slices.IsSorted(tokens) { // ID 依時間遞增
			t.Errorf("預期依序印 3 張，實際 %v", tokens)
		}
	})

	t.Run("印不出來的工作不會擋住後面的，下載失敗的會再給", func(t *testing.T) {
		t.Parallel()
		f := setUp(t)
		id, p := f.add(amy, main, "廚房")
		f.test(id)
		f.test(id)
		p.RejectNext("511 Media decoding error")
		f.poll(p)
		if got := len(p.Printed()); got != 1 {
			t.Errorf("預期跳過第一件、印出第二件，實際印了 %d 張", got)
		}
		f.test(id)
		p.RejectNext("520 Download timeout")
		f.poll(p)
		if got := len(p.Printed()); got != 2 {
			t.Errorf("下載逾時的應該再給一次，實際一共印了 %d 張", got)
		}
	})

	t.Run("缺紙與上蓋開啟：工作留著，門市裝置看到原因，恢復後印出", func(t *testing.T) {
		t.Parallel()
		f := setUp(t)
		id, p := f.add(amy, main, "廚房")
		f.test(id)
		for status, want := range map[string]apigen.PrinterStatus{
			devprinter.PaperOut: apigen.PrinterStatusPaperOut, devprinter.CoverOpen: apigen.PrinterStatusCoverOpen, "411 Paper jam": apigen.PrinterStatusError,
		} {
			p.SetStatus(status)
			if got := f.poll(p); got != 0 {
				t.Errorf("%s 時印了 %d 張", status, got)
			}
			if got := f.statuses()["廚房"]; got != want {
				t.Errorf("%s：預期 %s，實際 %s", status, want, got)
			}
		}
		p.SetStatus(devprinter.Ready)
		if got := f.poll(p); got != 1 {
			t.Errorf("恢復後預期印 1 張，實際 %d", got)
		}
		if got := f.statuses()["廚房"]; got != apigen.PrinterStatusOk {
			t.Errorf("恢復後預期正常，實際 %s", got)
		}
	})

	t.Run("兩台各自只拿到自己的，別的品牌也拿不到", func(t *testing.T) {
		t.Parallel()
		f := setUp(t)
		kitchen, kitchenPrinter := f.add(amy, main, "廚房")
		_, counterPrinter := f.add(amy, main, "櫃台")
		_, other := f.add(bob, "/brands/ramen-go/locations/main", "廚房")
		f.test(kitchen)
		if a, b := f.poll(counterPrinter), f.poll(other); a != 0 || b != 0 {
			t.Errorf("櫃台印了 %d 張、別的品牌印了 %d 張，預期都是 0", a, b)
		}
		if got := f.poll(kitchenPrinter); got != 1 {
			t.Errorf("廚房預期印 1 張，實際 %d", got)
		}
		// 就算知道工作的編號，別台也不能替它回報。
		f.test(kitchen)
		var job string
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT id::text FROM print_jobs WHERE finished_at IS NULL").Scan(&job); err != nil {
			t.Fatal(err)
		}
		apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{Method: "DELETE", Path: "/printers/" + path.Base(counterPrinter.URL) + "?code=200%20OK&token=" + job})
		if got := f.poll(kitchenPrinter); got != 1 {
			t.Errorf("別台回報不應該算數，廚房預期印 1 張，實際 %d", got)
		}
	})

	t.Run("離線超過 2 分鐘才提醒，恢復後依序印出，但不印前一天的", func(t *testing.T) {
		t.Parallel()
		f := setUp(t)
		id, p := f.add(amy, main, "廚房")
		if got := f.statuses()["廚房"]; got != apigen.PrinterStatusOk {
			t.Errorf("剛新增時還不用提醒，實際 %s", got)
		}
		f.poll(p)
		f.exec("UPDATE printers SET polled_at = now() - interval '121 seconds'")
		if got := f.statuses()["廚房"]; got != apigen.PrinterStatusOffline {
			t.Errorf("預期離線，實際 %s", got)
		}
		f.test(id)
		f.exec("UPDATE print_jobs SET created_at = now() - interval '25 hours'")
		f.test(id)
		if got := f.poll(p); got != 1 {
			t.Errorf("預期只印今天的 1 張，實際 %d", got)
		}
		if got := f.statuses()["廚房"]; got != apigen.PrinterStatusOk {
			t.Errorf("連線後預期正常，實際 %s", got)
		}
	})
}

func TestSubstitutePrinter(t *testing.T) {
	t.Parallel()
	f := setUp(t)
	kitchen, kitchenPrinter := f.add(amy, main, "廚房")
	counter, counterPrinter := f.add(amy, main, "櫃台")
	bar, _ := f.add(amy, main, "吧台")
	invalid := func(why string, r apitest.Request) {
		t.Helper()
		if got := apitest.Want[apigen.Error](t, f.API, http.StatusUnprocessableEntity, r); got.Code != "printer_substitute_invalid" {
			t.Errorf("%s：收到 %s", why, got.Code)
		}
	}

	// Given 廚房的出單機取走一件之後壞掉，還有一件在等。
	f.test(kitchen)
	f.test(kitchen)
	kitchenPrinter.LoseNextConfirmation()
	if _, err := kitchenPrinter.Poll(t.Context()); err != nil {
		t.Fatal(err)
	}

	// When 店長指定由櫃台代印。
	apitest.Want[any](t, f.API, http.StatusNoContent, f.substitute(kitchen, &counter))
	f.test(kitchen)

	// Then 沒有印完的與之後的都由櫃台印出，廚房不再拿到，也不用再提醒它離線。
	if got := f.poll(kitchenPrinter); got != 0 {
		t.Errorf("交給別台之後，廚房又印了 %d 張", got)
	}
	if got := f.poll(counterPrinter); got != 3 {
		t.Errorf("櫃台預期印 3 張，實際 %d", got)
	}
	if _, ok := f.statuses()["廚房"]; ok {
		t.Error("已經交給別台的出單機不用提醒")
	}

	// 代印只有一層。
	invalid("自己代印自己", f.substitute(bar, &bar))
	invalid("交給已經由別台代印的", f.substitute(bar, &kitchen))
	invalid("正在幫別台代印的又交出去", f.substitute(counter, &bar))
	unknown := uuid.New()
	invalid("不存在的出單機", f.substitute(bar, &unknown))

	// When 取消代印，Then 新的回到廚房，已經印出的不再印。
	// 櫃台取走後、回報前才取消的，回報仍然算數。
	f.test(kitchen)
	counterPrinter.LoseNextConfirmation()
	if _, err := counterPrinter.Poll(t.Context()); err != nil {
		t.Fatal(err)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, f.substitute(kitchen, nil))
	pages := counterPrinter.Printed()
	apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{
		Method: "DELETE", Path: "/printers/" + path.Base(counterPrinter.URL) + "?code=200%20OK&token=" + pages[len(pages)-1].Token,
	})
	f.test(kitchen)
	if got := f.poll(kitchenPrinter); got != 1 {
		t.Errorf("取消之後廚房預期只印新的 1 張，實際 %d", got)
	}

	// Given 又由櫃台代印，When 移除櫃台，Then 工作回到廚房。
	apitest.Want[any](t, f.API, http.StatusNoContent, f.substitute(kitchen, &counter))
	f.test(kitchen)
	apitest.Want[any](t, f.API, http.StatusNoContent, as("DELETE", printers+"/"+counter.String(), nil))
	if got := f.poll(kitchenPrinter); got != 1 {
		t.Errorf("移除代印的那一台後，廚房預期印 1 張，實際 %d", got)
	}
}

// 兩個店長同時把 A 交給 B、把 B 交給 A，不能兩個都成功，否則兩台的工作都沒有人印。
func TestSubstituteTogether(t *testing.T) {
	t.Parallel()
	f := setUp(t)
	a, _ := f.add(amy, main, "廚房")
	b, _ := f.add(amy, main, "櫃台")
	got := f.Together(t, "printers", f.substitute(a, &b), f.substitute(b, &a))
	slices.Sort(got)
	if !slices.Equal(got, []int{http.StatusNoContent, http.StatusUnprocessableEntity}) {
		t.Errorf("預期一個成功、一個被拒絕，實際 %v", got)
	}
}
