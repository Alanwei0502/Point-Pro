package device_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 換班與人員異動時會遇到的情境，見 docs/scenarios.md。

func floor(operator, location string) apitest.Request {
	return apitest.Request{Method: "GET", Path: location + "/floor", Operator: operator}
}

func TestTwoDevices(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.staff(t, main, "小陳", "101")
	counter, kitchen := f.bind(t, main), f.bind(t, main)
	first, second := f.operate(t, counter, "101"), f.operate(t, kitchen, "101")
	apitest.Want[any](t, f.API, http.StatusOK, floor(first, main))
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: "/device/operator", Operator: first})
	apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", floor(first, main))
	apitest.Want[any](t, f.API, http.StatusOK, floor(second, main)) // 廚房的平板不受影響
}

func TestManagerTransferred(t *testing.T) {
	t.Parallel()
	f := setup(t)
	const kim = "kim@example.com"
	token := apitest.Want[apigen.InvitationToken](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/sushi-go/invitations", As: amy, Body: map[string]any{
		"role": "manager", "displayName": "Kim", "locations": []string{"main"},
	}}).Token
	apitest.Want[any](t, f.API, http.StatusOK, apitest.Request{Method: "POST", Path: "/invitations/accept", As: kim, Body: apigen.InvitationTokenInput{Token: token}})
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/brands/sushi-go/pin", As: kim, Body: apigen.PinCredential{EmployeeNumber: "2", Pin: good}})
	device := f.bind(t, main)
	operator := f.operate(t, device, "2")
	apitest.Want[any](t, f.API, http.StatusOK, floor(operator, main))

	members := apitest.Want[[]apigen.Member](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/brands/sushi-go/members", As: amy})
	i := slices.IndexFunc(members, func(m apigen.Member) bool { return m.DisplayName == "Kim" })
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: "/brands/sushi-go/members/" + members[i].Id.String(), As: amy, Body: map[string]any{
		"role": "manager", "displayName": "Kim", "locations": []string{"taipei"},
	}})
	// 調到台北店之後，還開著的操作立刻失效，也不能再用這裡的裝置。
	apitest.WantError(t, f.API, http.StatusNotFound, "not_found", floor(operator, main))
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_incorrect", enter(device, "2", good))
	f.operate(t, f.bind(t, other), "2")
}

func TestGuessingTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.staff(t, main, "小陳", "101")
	device := f.bind(t, main)
	guesses := make([]apitest.Request, 6)
	for i := range guesses {
		guesses[i] = enter(device, "101", bad)
	}
	f.Together(t, "members", guesses...)
	// 一個一個檢查，第五次就鎖定，第六次不能再改到次數；不能靠同時送出繞過鎖定。
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "pin_incorrect", enter(device, "101", good))
}

func TestStaffWorksTheShift(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.staff(t, main, "小陳", "101")
	operator := f.operate(t, f.bind(t, main), "101")
	admin := func(method, path string, body any) apitest.Request {
		return apitest.Request{Method: method, Path: path, As: amy, Body: body}
	}
	staff := func(method, path string, body any) apitest.Request {
		return apitest.Request{Method: method, Path: path, Operator: operator, Body: body}
	}
	category := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, admin("POST", "/brands/sushi-go/menu/categories", apigen.CategoryInput{Name: "壽司"})).Id
	item := apigen.MenuItemInput{CategoryId: category, Name: "鮭魚", Price: 60, OptionGroups: []apigen.MenuOptionGroupInput{}}
	salmon := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, admin("POST", "/brands/sushi-go/menu/items", item)).Id

	t.Run("店員可以標記售完，不能改價格", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, staff("PUT", main+"/availability/"+salmon.String(), apigen.AvailabilityInput{Availability: "sold_out"}))
		item.Price = 1
		apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", staff("PUT", "/brands/sushi-go/menu/items/"+salmon.String(), item))
	})

	t.Run("店員不能改座位圖、店員資料或收款設定", func(t *testing.T) {
		for _, r := range []apitest.Request{
			staff("POST", main+"/staff", apigen.NewStaff{DisplayName: "x", EmployeeNumber: "9", Pin: good}),
			staff("PUT", main+"/floor-plan", apigen.FloorPlanInput{Tables: []apigen.Table{}, RemovedTables: []uuid.UUID{}, Plan: apigen.FloorPlan{Columns: 8, Rows: 8, Fixtures: []apigen.FloorFixture{}}}),
			staff("DELETE", main+"/line-pay", nil),
		} {
			apitest.WantError(t, f.API, http.StatusUnauthorized, "unauthorized", r)
		}
	})
}
