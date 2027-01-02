package waitlist_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/248。

const (
	amy   = "amy@example.com" // sushi-go 的管理者
	ben   = "ben@example.com" // 另一個品牌的管理者
	main  = "/brands/sushi-go/locations/main"
	other = "/brands/sushi-go/locations/taipei"
)

type fixture struct {
	*apitest.API
	a1, a2 uuid.UUID
}

func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{API: apitest.New(t)}
	for owner, slug := range map[string]string{amy: "sushi-go", ben: "ben-shop"} {
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands", As: owner, Body: apigen.NewBrand{
			Slug: slug, Name: slug, DisplayName: "Owner", Location: apigen.Location{Slug: "main", Name: "總店"},
		}})
	}
	f.Subscribe(t, "sushi-go", amy) // 免費方案只能有一家門市
	apitest.Want[any](t, f.API, http.StatusCreated, post("/brands/sushi-go/locations", apigen.Location{Slug: "taipei", Name: "台北店"}))
	f.a1, f.a2 = f.AddTable(t, main, amy, "A1", 4), f.AddTable(t, main, amy, "A2", 2)
	return f
}

func post(path string, body any) apitest.Request {
	return apitest.Request{Method: "POST", Path: path, As: amy, Body: body}
}

func join(location, name string, size int) apitest.Request {
	return post(location+"/waitlist", apigen.WaitlistInput{RequestId: uuid.New(), Name: name, PartySize: size})
}

func call(e uuid.UUID) apitest.Request   { return post(main+"/waitlist/"+e.String()+"/call", nil) }
func remove(e uuid.UUID) apitest.Request { return post(main+"/waitlist/"+e.String()+"/remove", nil) }

func seat(e uuid.UUID, size int, tables ...uuid.UUID) apitest.Request {
	return post(main+"/visits", apigen.SeatInput{PartySize: size, WaitlistId: &e, TableIds: tables})
}

func (f fixture) join(t *testing.T, name string, size int) apigen.WaitlistEntry {
	t.Helper()
	return apitest.Want[apigen.WaitlistEntry](t, f.API, http.StatusCreated, join(main, name, size))
}

func (f fixture) list(t *testing.T, location string) []apigen.WaitlistEntry {
	t.Helper()
	return apitest.Want[apigen.Waitlist](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: location + "/waitlist", As: amy}).Entries
}

func (f fixture) names(t *testing.T, location string) []string {
	t.Helper()
	names := []string{}
	for _, e := range f.list(t, location) {
		names = append(names, e.Name)
	}
	return names
}

func (f fixture) wantNames(t *testing.T, want ...string) {
	t.Helper()
	if got := f.names(t, main); !slices.Equal(got, want) {
		t.Errorf("候位的客人預期 %v，實際 %v", want, got)
	}
}

// age 把登記時間往前移，像是已經過了那麼久。
func (f fixture) age(t *testing.T, by time.Duration) {
	t.Helper()
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE waitlist_entries SET created_at = created_at - $1::interval", by); err != nil {
		t.Fatal(err)
	}
}

func TestWaitlist(t *testing.T) {
	t.Parallel()
	f := setup(t)
	phone := "0912-345-678"
	first := apigen.WaitlistInput{RequestId: uuid.New(), Name: "陳小姐", Phone: &phone, PartySize: 3}
	chen := apitest.Want[apigen.WaitlistEntry](t, f.API, http.StatusCreated, post(main+"/waitlist", first))

	t.Run("登記之後有號碼，依先後排列", func(t *testing.T) {
		f.join(t, "林先生", 2)
		got := f.list(t, main)
		if len(got) != 2 || got[0].Number != 1 || got[1].Number != 2 {
			t.Fatalf("號碼預期 1、2：%+v", got)
		}
		if e := got[0]; e.Name != "陳小姐" || *e.Phone != phone || e.PartySize != 3 || e.CalledAt != nil || time.Since(e.JoinedAt) > time.Minute {
			t.Errorf("內容不正確：%+v", e)
		}
		if got[1].Phone != nil {
			t.Errorf("沒有留電話就不應該有：%q", *got[1].Phone)
		}
	})

	t.Run("沒有收到回應再送一次，是同一組", func(t *testing.T) {
		again := apitest.Want[apigen.WaitlistEntry](t, f.API, http.StatusCreated, post(main+"/waitlist", first))
		if again.Id != chen.Id || again.Number != 1 {
			t.Errorf("應該是同一組：%+v", again)
		}
		f.wantNames(t, "陳小姐", "林先生")
	})

	t.Run("重送前改了內容，不會默默沿用舊的", func(t *testing.T) {
		name, size, number := first, first, first
		name.Name, size.PartySize, number.Phone = "陳先生", 5, nil
		for _, changed := range []apigen.WaitlistInput{name, size, number} {
			apitest.WantError(t, f.API, http.StatusConflict, "already_registered", post(main+"/waitlist", changed))
		}
		f.wantNames(t, "陳小姐", "林先生")
	})

	t.Run("叫號可以再叫一次，重新計算過了多久", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, call(chen.Id))
		called := f.list(t, main)[0].CalledAt
		if called == nil {
			t.Fatal("應該標示已經叫號")
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, call(chen.Id))
		if again := f.list(t, main)[0].CalledAt; !again.After(*called) {
			t.Errorf("再叫一次要更新時間：%v、%v", called, again)
		}
	})

	t.Run("別家門市各自取號，也碰不到這裡的客人", func(t *testing.T) {
		e := apitest.Want[apigen.WaitlistEntry](t, f.API, http.StatusCreated, join(other, "王先生", 2))
		if e.Number != 1 {
			t.Errorf("別家門市要從 1 開始，實際 %d", e.Number)
		}
		f.wantNames(t, "陳小姐", "林先生")
		for _, action := range []string{"call", "remove"} {
			apitest.WantError(t, f.API, http.StatusNotFound, "not_found", post(other+"/waitlist/"+chen.Id.String()+"/"+action, nil))
		}
		table := f.AddTable(t, other, amy, "B1", 4)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", post(other+"/visits", apigen.SeatInput{PartySize: 3, WaitlistId: &chen.Id, TableIds: []uuid.UUID{table}}))
	})

	t.Run("別的品牌看不到", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: main + "/waitlist", As: ben})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "POST", Path: "/brands/ben-shop/locations/main/waitlist/" + chen.Id.String() + "/remove", As: ben})
	})

	t.Run("沒有登入不能看", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: main + "/waitlist"})
	})

	t.Run("移除之後離開清單，不能再叫號、入座或移除", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, remove(chen.Id))
		f.wantNames(t, "林先生")
		for _, r := range []apitest.Request{call(chen.Id), remove(chen.Id), seat(chen.Id, 3, f.a1)} {
			apitest.WantError(t, f.API, http.StatusConflict, "waitlist_closed", r)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "waitlist_closed", post(main+"/waitlist", first)) // 很晚才重送
		if e := f.join(t, "黃小姐", 2); e.Number != 3 {
			t.Errorf("移除的號碼不能再用，預期 3，實際 %d", e.Number)
		}
	})

	t.Run("品牌停用時只能看", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: "/platform/brands/sushi-go/suspension", As: "ops@example.com", PlatformAdmin: true, Body: apigen.SuspensionInput{Suspended: true},
		})
		f.wantNames(t, "林先生", "黃小姐")
		apitest.WantError(t, f.API, http.StatusForbidden, "brand_suspended", join(main, "張先生", 2))
	})
}

func TestSeatFromWaitlist(t *testing.T) {
	t.Parallel()
	f := setup(t)
	chen, lin := f.join(t, "陳小姐", 3), f.join(t, "林先生", 2)

	t.Run("桌子剛被坐走時，這一組仍然在候位", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusCreated, post(main+"/visits", apigen.SeatInput{PartySize: 2, TableIds: []uuid.UUID{f.a1}}))
		apitest.WantError(t, f.API, http.StatusConflict, "table_occupied", seat(chen.Id, 3, f.a1))
		f.wantNames(t, "陳小姐", "林先生")
	})

	t.Run("兩人桌空出來，可以先帶後面兩位的客人", func(t *testing.T) {
		visit := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, seat(lin.Id, 2, f.a2)).Id
		f.wantNames(t, "陳小姐")
		v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/visits/" + visit.String(), As: amy})
		if v.PartySize != 2 || !slices.Equal(v.Tables, []string{"A2"}) {
			t.Errorf("來客不正確：%+v", v)
		}
	})

	t.Run("入座之後馬上清除稱呼與電話，只記得是哪一組來客", func(t *testing.T) {
		var name string
		var visit *uuid.UUID
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT guest_name || guest_phone, visit_id FROM waitlist_entries WHERE id = $1", lin.Id).Scan(&name, &visit); err != nil {
			t.Fatal(err)
		}
		if name != "" || visit == nil {
			t.Errorf("預期沒有個資而且有來客：%q %v", name, visit)
		}
	})

	t.Run("不能同時是訂位與候位的客人", func(t *testing.T) {
		id := uuid.New()
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "invalid_request", post(main+"/visits", apigen.SeatInput{
			PartySize: 3, WaitlistId: &chen.Id, ReservationId: &id, TableIds: []uuid.UUID{f.a1},
		}))
		f.wantNames(t, "陳小姐")
	})
}

func TestWaitlistTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)

	t.Run("兩台平板同時登記，號碼不重複", func(t *testing.T) {
		if got := f.Together(t, "locations", join(main, "陳小姐", 3), join(main, "林先生", 2)); !slices.Equal(got, []int{201, 201}) {
			t.Fatalf("兩組都要登記成功：%v", got)
		}
		if got := f.list(t, main); len(got) != 2 || got[0].Number != 1 || got[1].Number != 2 {
			t.Errorf("號碼預期 1、2：%+v", got)
		}
	})
	both := f.names(t, main) // 同時登記的兩組，誰先拿到號碼不一定

	t.Run("同一次登記同時送出兩次，只有一組", func(t *testing.T) {
		r := join(main, "王先生", 4)
		if got := f.Together(t, "locations", r, r); !slices.Equal(got, []int{201, 201}) {
			t.Fatalf("兩次都要成功：%v", got)
		}
		f.wantNames(t, both[0], both[1], "王先生")
	})

	oneWins := func(t *testing.T, won int, requests ...apitest.Request) {
		t.Helper()
		got := f.Together(t, "waitlist_entries", requests...)
		ok := slices.DeleteFunc(slices.Clone(got), func(c int) bool { return c == http.StatusConflict })
		if len(got)-len(ok) != 1 || len(ok) != 1 || won != 0 && ok[0] != won {
			t.Errorf("預期一邊成功、一邊 409：%v", got)
		}
	}

	t.Run("兩台平板同時帶同一組入座，只有一邊成功", func(t *testing.T) {
		e := f.list(t, main)[0]
		// 不同的桌子：擋下來的要是候位，不是桌子。第二個請求會停在門市的鎖。
		oneWins(t, http.StatusCreated, seat(e.Id, 3, f.a1), seat(e.Id, 3, f.a2))
		f.wantNames(t, both[1], "王先生")
	})

	t.Run("一台移除、另一台同時入座，只有一邊成功", func(t *testing.T) {
		if _, err := f.DB.Admin.Exec(t.Context(), "DELETE FROM table_holds"); err != nil { // 空出桌子
			t.Fatal(err)
		}
		e := f.list(t, main)[0]
		oneWins(t, 0, seat(e.Id, 2, f.a2), remove(e.Id))
		f.wantNames(t, "王先生")
	})
}

func TestWaitlistExpires(t *testing.T) {
	t.Parallel()
	f := setup(t)
	old := f.join(t, "陳小姐", 3)

	f.age(t, 11*time.Hour)
	if e := f.join(t, "林先生", 2); e.Number != 2 {
		t.Errorf("同一天的號碼要接著，預期 2，實際 %d", e.Number)
	}
	f.age(t, 2*time.Hour)
	f.wantNames(t, "林先生")
	apitest.WantError(t, f.API, http.StatusConflict, "waitlist_closed", call(old.Id))
	apitest.WantError(t, f.API, http.StatusConflict, "waitlist_closed", seat(old.Id, 3, f.a1))

	f.age(t, 11*time.Hour)
	f.wantNames(t)
	if e := f.join(t, "王先生", 2); e.Number != 1 {
		t.Errorf("隔天要從 1 開始，實際 %d", e.Number)
	}
}
