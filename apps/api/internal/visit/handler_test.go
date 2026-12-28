package visit_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

const (
	amy   = "amy@example.com" // sushi-go 的管理者
	ben   = "ben@example.com" // 另一個品牌的管理者
	main  = "/brands/sushi-go/locations/main"
	other = "/brands/sushi-go/locations/taipei"
)

type fixture struct {
	*apitest.API
	a1, a2, a3 uuid.UUID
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
	apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/locations", As: amy, Body: apigen.Location{Slug: "taipei", Name: "台北店"}})
	table := func(name string) uuid.UUID {
		return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{
			Method: "POST", Path: main + "/tables", As: amy, Body: apigen.TableInput{Name: name, Capacity: 4},
		}).Id
	}
	f.a1, f.a2, f.a3 = table("A1"), table("A2"), table("A3")
	return f
}

func post(path string, body any) apitest.Request {
	return apitest.Request{Method: "POST", Path: path, As: amy, Body: body}
}

func seat(reservation *uuid.UUID, tables ...uuid.UUID) apitest.Request {
	return post(main+"/visits", apigen.SeatInput{PartySize: 2, ReservationId: reservation, TableIds: tables})
}

func (f fixture) seat(t *testing.T, reservation *uuid.UUID, tables ...uuid.UUID) string {
	t.Helper()
	return main + "/visits/" + apitest.Want[apigen.Created](t, f.API, http.StatusCreated, seat(reservation, tables...)).Id.String()
}

func (f fixture) floor(t *testing.T) apigen.Floor {
	t.Helper()
	return apitest.Want[apigen.Floor](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor", As: amy})
}

// reserve 直接寫入一筆在 startsIn 之後開始的訂位：透過 API 只能訂在固定的時段。
func (f fixture) reserve(t *testing.T, table uuid.UUID, startsIn time.Duration) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := f.DB.Admin.QueryRow(t.Context(), `
		WITH r AS (INSERT INTO reservations (brand_id, location_id, token_hash, starts_at, ends_at, party_size, guest_name, guest_phone)
		           SELECT brand_id, location_id, uuidv7()::text::bytea, $2::timestamptz, $2::timestamptz + interval '90 minutes', 2, '王小明', '0912345678'
		           FROM dining_tables WHERE id = $1 RETURNING *),
		h AS (INSERT INTO table_holds (brand_id, location_id, table_id, reservation_id, period)
		      SELECT brand_id, location_id, $1, id, tstzrange(starts_at, ends_at) FROM r)
		SELECT id FROM r`, table, time.Now().Add(startsIn)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func lookup(token string) apitest.Request {
	return apitest.Request{Method: "POST", Path: "/visits/lookup", Body: apigen.VisitToken{Token: token}}
}

func (f fixture) qr(t *testing.T, visit string) string {
	t.Helper()
	link := apitest.Want[apigen.OrderLink](t, f.API, http.StatusCreated, post(visit+"/order-link", nil)).Url
	token, ok := strings.CutPrefix(link, "http://sushi-go.pointpro.test/o/")
	if !ok {
		t.Fatalf("點餐網址不正確：%s", link)
	}
	return token
}

func TestSeating(t *testing.T) {
	f := setup(t)
	visit := f.seat(t, nil, f.a1, f.a2)

	t.Run("併桌：兩張桌子都屬於同一組來客", func(t *testing.T) {
		floor := f.floor(t)
		if len(floor.Visits) != 1 || len(floor.Tables) != 3 {
			t.Fatalf("現場狀態不正確：%+v", floor)
		}
		for i, occupied := range []bool{true, true, false} {
			if (floor.Tables[i].VisitId != nil) != occupied {
				t.Errorf("%s 的狀態不正確", floor.Tables[i].Name)
			}
		}
		v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy})
		if !slices.Equal(v.Tables, []string{"A1", "A2"}) {
			t.Errorf("桌位不正確：%v", v.Tables)
		}
	})

	t.Run("有人坐的桌子不能再入座，超過預計時間也一樣", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "table_occupied", seat(nil, f.a2, f.a3))
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE table_holds SET period = tstzrange(now() - interval '3 hours', now() - interval '1 hour')"); err != nil {
			t.Fatal(err)
		}
		apitest.WantError(t, f.API, http.StatusConflict, "table_occupied", seat(nil, f.a1))
	})

	t.Run("離席之後桌子可以再用，不能重複離席", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", post(visit+"/end", nil))
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", post(visit+"/order-link", nil))
		f.seat(t, nil, f.a1)
	})

	t.Run("別的門市與品牌看不到", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", seat(nil, uuid.New()))
		elsewhere := strings.Replace(visit, main, other, 1)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: elsewhere, As: amy})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", post(elsewhere+"/end", nil))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "GET", Path: visit, As: ben})
	})
}

func TestSeatingAroundReservations(t *testing.T) {
	f := setup(t)

	t.Run("現場客只能坐到下一筆訂位開始", func(t *testing.T) {
		f.reserve(t, f.a1, 30*time.Minute)
		visit := f.seat(t, nil, f.a1)
		var minutes float64
		if err := f.DB.Admin.QueryRow(t.Context(),
			"SELECT extract(epoch FROM upper(period) - lower(period)) / 60 FROM table_holds WHERE visit_id IS NOT NULL").Scan(&minutes); err != nil {
			t.Fatal(err)
		}
		if minutes < 29 || minutes > 30 {
			t.Errorf("應該佔用到訂位開始（約 30 分鐘），實際 %.1f 分鐘", minutes)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
	})

	t.Run("保留中的桌子留給訂位的客人", func(t *testing.T) {
		id := f.reserve(t, f.a2, -5*time.Minute)
		apitest.WantError(t, f.API, http.StatusConflict, "table_reserved", seat(nil, f.a2))

		// 入座失敗時整個交易復原，訂位還在等待。
		other := f.seat(t, nil, f.a3)
		apitest.WantError(t, f.API, http.StatusConflict, "table_occupied", seat(&id, f.a3))
		apitest.Want[any](t, f.API, http.StatusNoContent, post(other+"/end", nil))

		visit := f.seat(t, &id, f.a3) // 可以改坐別的桌子
		if v := apitest.Want[apigen.Visit](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: visit, As: amy}); v.GuestName != "王小明" {
			t.Errorf("應該帶入訂位姓名：%+v", v)
		}
		f.seat(t, nil, f.a2) // 原本保留的桌子已經釋出
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", seat(&id, f.a1))
	})
}

func TestGuestLink(t *testing.T) {
	f := setup(t)
	visit := f.seat(t, nil, f.a1)
	first, second := f.qr(t, visit), f.qr(t, visit)

	for _, token := range []string{first, second} {
		v := apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, lookup(token))
		if v.Ended || v.Location.Slug != "main" || !slices.Equal(v.Tables, []string{"A1"}) {
			t.Errorf("顧客看到的內容不正確：%+v", v)
		}
	}
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", lookup("nope"))
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", lookup(first[:len(first)-4]+"AAAA"))

	apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
	if v := apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, lookup(first)); !v.Ended || len(v.Tables) != 0 {
		t.Errorf("離席後只應該回傳已經結束：%+v", v)
	}
}
