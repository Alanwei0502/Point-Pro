package menu_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

const presets = brand + "/menu/option-group-presets"

func spice() apigen.OptionGroupPresetInput {
	return apigen.OptionGroupPresetInput{
		Name: "辣度", MinSelect: 1, MaxSelect: 1,
		Options: []apigen.PresetOption{{Name: "不辣"}, {Name: "特辣", PriceDelta: 10}},
	}
}

func (f fixture) preset(t *testing.T, input apigen.OptionGroupPresetInput) uuid.UUID {
	t.Helper()
	return apitest.Want[apigen.Created](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: presets, As: amy, Body: input}).Id
}

func (f fixture) presets(t *testing.T) []apigen.OptionGroupPreset {
	t.Helper()
	return apitest.Want[[]apigen.OptionGroupPreset](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: presets, As: amy})
}

func TestOptionGroupPresets(t *testing.T) {
	f := setup(t)
	if got := f.presets(t); got == nil || len(got) != 0 {
		t.Errorf("一開始應該是空的清單：%+v", got)
	}

	spiceID := f.preset(t, spice())
	extras := spice()
	extras.Name, extras.MinSelect, extras.MaxSelect = "加料", 0, 2
	extrasID := f.preset(t, extras)

	t.Run("依建立順序排列，內容完整", func(t *testing.T) {
		got := f.presets(t)
		if len(got) != 2 || got[0].Id != spiceID || got[1].Id != extrasID {
			t.Fatalf("清單不正確：%+v", got)
		}
		if got[1].Name != "加料" || got[1].MinSelect != 0 || got[1].MaxSelect != 2 || !slices.Equal(got[1].Options, extras.Options) {
			t.Errorf("內容不正確：%+v", got[1])
		}
	})

	t.Run("修改", func(t *testing.T) {
		in := spice()
		in.Options = append(in.Options, apigen.PresetOption{Name: "小辣"})
		in.MaxSelect = 3
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "PUT", Path: presets + "/" + spiceID.String(), As: amy, Body: in})
		if got := f.presets(t)[0]; got.Id != spiceID || got.MaxSelect != 3 || !slices.Equal(got.Options, in.Options) {
			t.Errorf("修改結果不正確：%+v", got)
		}
	})

	t.Run("名稱在品牌內不能重複", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusConflict, "preset_name_taken", apitest.Request{Method: "POST", Path: presets, As: amy, Body: spice()})
		apitest.WantError(t, f.API, http.StatusConflict, "preset_name_taken", apitest.Request{Method: "PUT", Path: presets + "/" + extrasID.String(), As: amy, Body: spice()})
		apitest.Want[any](t, f.API, http.StatusCreated, apitest.Request{Method: "POST", Path: "/brands/ben-shop/menu/option-group-presets", As: ben, Body: spice()})
	})

	t.Run("不合理的內容", func(t *testing.T) {
		tooMany, reversed, empty := spice(), spice(), spice()
		tooMany.Name, tooMany.MaxSelect = "a", 3
		reversed.Name, reversed.MinSelect = "b", 2
		empty.Name, empty.Options = "c", []apigen.PresetOption{}
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "option_group_range", apitest.Request{Method: "POST", Path: presets, As: amy, Body: tooMany})
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "option_group_range", apitest.Request{Method: "POST", Path: presets, As: amy, Body: reversed})
		apitest.WantError(t, f.API, http.StatusBadRequest, "invalid_request", apitest.Request{Method: "POST", Path: presets, As: amy, Body: empty})
	})

	t.Run("只有自己品牌的管理者可以使用", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", apitest.Request{Method: "GET", Path: presets, As: kim})
		apitest.WantError(t, f.API, http.StatusForbidden, "forbidden", apitest.Request{Method: "POST", Path: presets, As: kim, Body: spice()})
		// 用自己品牌的網址帶別的品牌的 ID：RLS 讓它查不到。
		foreign := "/brands/ben-shop/menu/option-group-presets/" + extrasID.String()
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "PUT", Path: foreign, As: ben, Body: extras})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", apitest.Request{Method: "DELETE", Path: foreign, As: ben})
	})

	t.Run("刪除", func(t *testing.T) {
		del := apitest.Request{Method: "DELETE", Path: presets + "/" + spiceID.String(), As: amy}
		apitest.Want[any](t, f.API, http.StatusNoContent, del)
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", del)
		if got := f.presets(t); len(got) != 1 || got[0].Id != extrasID {
			t.Errorf("應該只剩下加料：%+v", got)
		}
	})
}
