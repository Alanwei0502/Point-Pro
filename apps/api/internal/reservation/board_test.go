package reservation_test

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

func (f fixture) day(t *testing.T, at time.Time) apigen.ReservationDay {
	t.Helper()
	return apitest.Want[apigen.ReservationDay](t, f.API, http.StatusOK, apitest.Request{
		Method: "GET", Path: main + "/reservations?date=" + at.Format(time.DateOnly), As: amy,
	})
}

// table 是桌號對應的 ID。
func (f fixture) table(t *testing.T, name string) uuid.UUID {
	t.Helper()
	for _, x := range f.day(t, time.Now()).Tables {
		if x.Name == name {
			return x.Id
		}
	}
	t.Fatalf("找不到桌位 %s", name)
	return uuid.Nil
}

func input(at time.Time, party int, tables ...uuid.UUID) apigen.StaffReservationInput {
	in := apigen.StaffReservationInput{StartsAt: at, PartySize: party, Name: "林先生", Phone: "0987-654-321"}
	if len(tables) > 0 {
		in.TableIds = &tables
	}
	return in
}

func create(in apigen.StaffReservationInput) apitest.Request {
	return resend(uuid.New(), in)
}

// resend 用指定的識別碼新增訂位。
func resend(request uuid.UUID, in apigen.StaffReservationInput) apitest.Request {
	return apitest.Request{Method: "POST", Path: main + "/reservations", As: amy, Body: apigen.NewStaffReservation{
		RequestId: request, StartsAt: in.StartsAt, PartySize: in.PartySize, Name: in.Name, Phone: in.Phone,
		Email: in.Email, Note: in.Note, TableIds: in.TableIds,
	}}
}

func update(id uuid.UUID, in apigen.StaffReservationInput) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/reservations/" + id.String(), As: amy, Body: in}
}

func (f fixture) create(t *testing.T, in apigen.StaffReservationInput) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, create(in)).Id
}

func TestStaffChoosesTables(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)
	a1, a2 := f.table(t, "A1"), f.table(t, "A2")

	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "tables_too_small", create(input(at, 3, a1)))
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", create(input(at, 2, uuid.New())))

	// 兩個人系統會分配 A1，這裡指定大桌。
	id := f.create(t, input(at, 2, a2))
	day := f.day(t, at)
	if len(day.Holds) != 1 || day.Holds[0].TableId != a2 || *day.Holds[0].ReservationId != id || day.Holds[0].PartySize != 2 ||
		!day.Holds[0].EndsAt.Equal(at.Add(90*time.Minute)) {
		t.Errorf("桌位佔用不正確：%+v", day.Holds)
	}
	// 晚 60 分鐘仍然重疊，90 分鐘剛好接上。
	apitest.WantError(t, f.API, http.StatusConflict, "table_unavailable", create(input(at.Add(time.Hour), 2, a2)))
	f.create(t, input(at.Add(90*time.Minute), 6, a1, a2))
}

func TestReservationDay(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)
	f.create(t, input(at, 2))
	cancelled := f.create(t, input(at, 3))
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
		Method: "POST", Path: main + "/reservations/" + cancelled.String() + "/cancel", As: amy,
	})

	day := f.day(t, at)
	if len(day.Tables) != 2 || len(day.Slots) == 0 || day.DiningMinutes != 90 || !day.BookableFrom.Before(day.Now) {
		t.Errorf("內容不正確：%+v", day)
	}
	if len(day.Week) != 7 || day.Week[0].Date.Weekday() != time.Monday {
		t.Fatalf("一週要從星期一開始：%+v", day.Week)
	}
	for _, d := range day.Week {
		want := apigen.ReservationWeekday{Date: d.Date, Open: true}
		if d.Date.String() == at.Format(time.DateOnly) { // 取消的不算
			want.Reservations, want.People = 1, 2
		}
		if d != want {
			t.Errorf("預期 %+v，實際 %+v", want, d)
		}
	}
}

func TestUpdateReservation(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)
	a1, a2 := f.table(t, "A1"), f.table(t, "A2")
	id := f.create(t, input(at, 2, a1))
	other := f.create(t, input(at, 2, a2))

	t.Run("桌子被別人訂走就不能換過去，原本的桌子還在", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "table_unavailable", update(id, input(at, 2, a2)))
		if holds := f.day(t, at).Holds; len(holds) != 2 {
			t.Errorf("失敗時不能動到桌位：%+v", holds)
		}
	})

	t.Run("可以往後半小時，和自己原本的時間重疊也沒關係", func(t *testing.T) {
		later := at.Add(30 * time.Minute)
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, input(later, 1, a1)))
		list := f.list(t, at)
		if i := slices.IndexFunc(list, func(r apigen.Reservation) bool { return r.Id == id }); i < 0 ||
			!list[i].StartsAt.Equal(later) || !list[i].EndsAt.Equal(later.Add(90*time.Minute)) || list[i].PartySize != 1 {
			t.Errorf("修改沒有生效：%+v", list)
		}
	})

	t.Run("改到另一天並換桌", func(t *testing.T) {
		next := at.AddDate(0, 0, 1)
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, input(next, 4)))
		if list := f.list(t, next); len(list) != 1 || !slices.Equal(list[0].Tables, []string{"A2"}) {
			t.Errorf("新的一天不正確：%+v", list)
		}
		if list := f.list(t, at); len(list) != 1 || list[0].Id != other {
			t.Errorf("原本的一天不正確：%+v", list)
		}
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "slot_unavailable", update(id, input(next.Add(time.Minute), 4)))
	})

	t.Run("已經過了開始時間仍然可以換桌，但不能改到過去", func(t *testing.T) {
		if _, err := f.DB.Admin.Exec(t.Context(),
			"UPDATE reservations SET starts_at = now() - interval '40 minutes', ends_at = now() + interval '50 minutes' WHERE id = $1", other); err != nil {
			t.Fatal(err)
		}
		var starts time.Time
		if err := f.DB.Admin.QueryRow(t.Context(), "SELECT starts_at FROM reservations WHERE id = $1", other).Scan(&starts); err != nil {
			t.Fatal(err)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, update(other, input(starts, 2, a1)))
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "slot_unavailable", update(other, input(at.AddDate(0, 0, -3), 2)))
	})

	t.Run("取消之後不能修改，別的品牌也不能", func(t *testing.T) {
		req := update(id, input(at, 2))
		req.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", req)
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "POST", Path: main + "/reservations/" + id.String() + "/cancel", As: amy})
		apitest.WantError(t, f.API, http.StatusConflict, "reservation_closed", update(id, input(at, 2)))
	})
}

func TestUpdateReservationMail(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)
	tok := f.book(t, at, 2) // 顧客線上訂位，email 是 guest@example.com
	f.Mail.Take()
	id := f.list(t, at)[0].Id
	save := func(at time.Time, email, note string) {
		t.Helper()
		in := input(at, 2)
		in.Email, in.Note = &email, note
		apitest.Want[any](t, f.API, http.StatusNoContent, update(id, in))
	}

	save(at, "guest@example.com", "靠窗")
	if mail := f.Mail.Take(); len(mail) != 0 {
		t.Errorf("只改備註不用通知：%+v", mail)
	}
	save(at.Add(time.Hour), "guest@example.com", "靠窗")
	if mail := f.Mail.Take(); len(mail) != 1 || !strings.Contains(mail[0].Subject, "訂位已更改") || !strings.Contains(mail[0].Text, "19:00") {
		t.Errorf("更改通知不正確：%+v", mail)
	}
	if r := apitest.Want[apigen.GuestReservation](t, f.API, http.StatusOK, withToken("lookup", tok)); !r.StartsAt.Equal(at.Add(time.Hour)) {
		t.Errorf("原本的連結要看得到新的時間：%+v", r)
	}

	save(at.Add(time.Hour), "new@example.com", "靠窗")
	mail := f.Mail.Take()
	if len(mail) != 1 || mail[0].To != "new@example.com" || !strings.Contains(mail[0].Text, "/r/") {
		t.Fatalf("新的 email 要收到確認信：%+v", mail)
	}
	_, rest, _ := strings.Cut(mail[0].Text, "/r/")
	apitest.Want[apigen.GuestReservation](t, f.API, http.StatusOK, withToken("lookup", strings.TrimSpace(rest)))
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", withToken("lookup", tok))
}

func TestSearchReservations(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)
	add := func(days int, name, phone string) uuid.UUID {
		in := input(at.AddDate(0, 0, days), 2)
		in.Name, in.Phone = name, phone
		return f.create(t, in)
	}
	wang := add(0, "王小明", "0912-345-678")
	later := add(5, "Wang Amy", "+886 922 333 678")
	gone := add(1, "王大明", "0933000111")
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "POST", Path: main + "/reservations/" + gone.String() + "/cancel", As: amy})

	for query, want := range map[string][]uuid.UUID{
		"王": {wang}, " wang ": {later}, "678": {wang, later}, "0912345": {wang}, "345-678": {wang}, "王 6": {}, "%": {}, "000": {},
	} {
		found := []uuid.UUID{}
		for _, r := range apitest.Want[[]apigen.Reservation](t, f.API, http.StatusOK, apitest.Request{
			Method: "POST", Path: main + "/reservations/search", As: amy, Body: apigen.ReservationSearch{Query: query},
		}) {
			found = append(found, r.Id)
		}
		if !slices.Equal(found, want) {
			t.Errorf("搜尋 %q：預期 %v，實際 %v", query, want, found)
		}
	}
}

func TestGuestHistory(t *testing.T) {
	f := setup(t)
	at := tomorrow(t, 18, 0)
	for i, x := range []struct{ phone, status string }{
		{"0912-345-678", "no_show"}, {"+886 912 345 678", "seated"}, {"0912345678", "seated"}, {"0912345678", "cancelled"}, {"0900000000", "no_show"},
	} {
		in := input(at.AddDate(0, 0, i+1), 2)
		in.Phone = x.phone
		id := f.create(t, in)
		if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE reservations SET status = $2::reservation_status WHERE id = $1", id, x.status); err != nil {
			t.Fatal(err)
		}
	}
	in := input(at, 2)
	in.Phone = "(0912) 345 678"
	f.create(t, in)
	if r := f.list(t, at)[0]; r.PastVisits != 2 || r.PastNoShows != 1 {
		t.Errorf("同一支電話不管怎麼寫都要認得：%+v", r)
	}
}
