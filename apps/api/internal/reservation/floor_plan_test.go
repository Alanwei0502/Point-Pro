package reservation_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

type placed = struct {
	Id        uuid.UUID             `json:"id"`
	Placement apigen.TablePlacement `json:"placement"`
}

func at(id uuid.UUID, x, y, size int) placed {
	return placed{id, apigen.TablePlacement{X: x, Y: y, Width: size, Height: size, Shape: apigen.ShapeRound}}
}

func savePlan(as, brand string, fixtures []apigen.FloorFixture, tables ...placed) apitest.Request {
	if tables == nil {
		tables = []placed{} // nil 會變成 JSON 的 null，不符合契約
	}
	return apitest.Request{Method: "PUT", Path: "/brands/" + brand + "/locations/main/floor-plan", As: as, Body: apigen.FloorPlanInput{
		Plan: apigen.FloorPlan{Columns: 10, Rows: 8, Fixtures: fixtures}, Tables: tables,
	}}
}

func TestFloorPlan(t *testing.T) {
	f := setup(t)
	list := func() map[string]*apigen.TablePlacement {
		t.Helper()
		out := map[string]*apigen.TablePlacement{}
		for _, x := range apitest.Want[[]apigen.Table](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/tables", As: amy}) {
			out[x.Name] = x.Placement
		}
		return out
	}
	plan := func() apigen.FloorPlan {
		t.Helper()
		return apitest.Want[apigen.FloorPlan](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/floor-plan", As: amy})
	}
	ids := map[string]uuid.UUID{}
	for _, x := range apitest.Want[[]apigen.Table](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/tables", As: amy}) {
		ids[x.Name] = x.Id
	}
	a1, a2 := ids["A1"], ids["A2"]
	door := []apigen.FloorFixture{{Label: "門口", X: 0, Y: 0, Width: 4, Height: 1}}

	if p := plan(); p.Columns != 24 || p.Rows != 14 || len(p.Fixtures) != 0 || list()["A1"] != nil {
		t.Fatalf("還沒畫過座位圖時應該是預設大小、沒有任何東西：%+v", p)
	}

	t.Run("儲存後讀得回來，沒列出的桌位變成還沒擺放", func(t *testing.T) {
		// 桌位可以貼齊邊界、彼此相鄰，也可以和固定設施重疊。
		apitest.Want[any](t, f.API, http.StatusNoContent, savePlan(amy, "sushi-go", door, at(a1, 0, 0, 2), at(a2, 2, 0, 8)))
		if p := plan(); p.Columns != 10 || p.Rows != 8 || len(p.Fixtures) != 1 || p.Fixtures[0] != door[0] {
			t.Errorf("座位圖不正確：%+v", p)
		}
		got := list()
		if got["A1"] == nil || *got["A1"] != at(a1, 0, 0, 2).Placement || got["A2"] == nil || *got["A2"] != at(a2, 2, 0, 8).Placement {
			t.Errorf("桌位的位置不正確：%+v", got)
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, savePlan(amy, "sushi-go", []apigen.FloorFixture{}, at(a2, 0, 0, 2)))
		if got := list(); got["A1"] != nil || got["A2"] == nil || len(plan().Fixtures) != 0 {
			t.Errorf("應該整份取代：%+v", got)
		}
	})

	t.Run("超出範圍、重疊或重複的不能儲存，原本的座位圖不變", func(t *testing.T) {
		before := *list()["A2"]
		for name, bad := range map[string]apitest.Request{
			"桌位超出右邊":  savePlan(amy, "sushi-go", door, at(a1, 9, 0, 2)),
			"桌位超出下面":  savePlan(amy, "sushi-go", door, at(a1, 0, 7, 2)),
			"固定設施超出":  savePlan(amy, "sushi-go", []apigen.FloorFixture{{Label: "牆", X: 8, Y: 0, Width: 3, Height: 1}}),
			"桌位重疊":    savePlan(amy, "sushi-go", door, at(a1, 0, 0, 3), at(a2, 2, 2, 3)),
			"同一張桌子兩次": savePlan(amy, "sushi-go", door, at(a1, 0, 0, 2), at(a1, 4, 4, 2)),
		} {
			t.Run(name, func(t *testing.T) {
				apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "floor_plan_invalid", bad)
			})
		}
		if got := list(); got["A2"] == nil || *got["A2"] != before {
			t.Errorf("失敗時不應該改到資料：%+v", got["A2"])
		}
	})

	t.Run("動不到其他品牌的桌位", func(t *testing.T) {
		before := *list()["A2"]
		apitest.Want[any](t, f.API, http.StatusNoContent, savePlan(ben, "ben-shop", door, at(a2, 5, 5, 1)))
		if got := list(); got["A2"] == nil || *got["A2"] != before {
			t.Errorf("別的品牌改到了桌位：%+v", got["A2"])
		}
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", savePlan(ben, "sushi-go", door))
	})

	t.Run("移除的桌位會略過", func(t *testing.T) {
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/tables/" + a1.String(), As: amy})
		apitest.Want[any](t, f.API, http.StatusNoContent, savePlan(amy, "sushi-go", door, at(a1, 0, 0, 2), at(a2, 4, 4, 2)))
		if got := list(); len(got) != 1 || got["A2"] == nil {
			t.Errorf("桌位不正確：%+v", got)
		}
	})
}
