package order

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

func TestPrice(t *testing.T) {
	ramen, tea, gone := uuid.New(), uuid.New(), uuid.New()
	noodle, topping := uuid.New(), uuid.New()
	thin, thick, egg, pork, corn := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	c := catalog{
		items: map[uuid.UUID]dbgen.MenuItem{
			ramen: {ID: ramen, Name: "拉麵", Price: 200}, tea: {ID: tea, Name: "茶", Price: 30}, gone: {ID: gone, Name: "售完", Price: 10},
		},
		groups: map[uuid.UUID][]dbgen.OptionGroup{ramen: {
			{ID: noodle, Name: "麵條", MinSelect: 1, MaxSelect: 1},
			{ID: topping, Name: "加料", MinSelect: 0, MaxSelect: 2},
		}},
		options: map[uuid.UUID][]dbgen.Option{
			noodle:  {{ID: thin, Name: "細"}, {ID: thick, Name: "粗"}},
			topping: {{ID: egg, Name: "蛋", PriceDelta: 20}, {ID: pork, Name: "叉燒", PriceDelta: 60}, {ID: corn, Name: "玉米", PriceDelta: 10}},
		},
		unavailable: map[uuid.UUID]bool{gone: true},
	}
	order := func(item uuid.UUID, quantity int, options ...uuid.UUID) apigen.OrderLineInput {
		return apigen.OrderLineInput{ItemId: item, Quantity: quantity, OptionIds: options}
	}

	lines, err := c.price([]apigen.OrderLineInput{order(ramen, 2, pork, thin, egg), order(tea, 1)}, 590)
	if err != nil {
		t.Fatal(err)
	}
	// 選項依菜單的順序排列，和點選的先後無關。
	got := lines[0]
	if got.unitPrice != 280 || len(got.options) != 3 || got.options[0].Name != "細" || got.options[1].Name != "蛋" || got.options[2].Group != "加料" {
		t.Errorf("快照不正確：%+v", got)
	}

	for name, tc := range map[string]struct {
		line apigen.OrderLineInput
		code string
	}{
		"沒選必選的":      {order(ramen, 1), "option_selection_invalid"},
		"單選選了兩個":     {order(ramen, 1, thin, thick), "option_selection_invalid"},
		"超過上限":       {order(ramen, 1, thin, egg, pork, corn), "option_selection_invalid"},
		"同一個選項重複":    {order(ramen, 1, thin, egg, egg), "option_selection_invalid"},
		"別的餐點的選項":    {order(tea, 1, egg), "option_selection_invalid"},
		"售完":         {order(gone, 1), "item_unavailable"},
		"不存在的餐點":     {order(uuid.New(), 1), "item_unavailable"},
		"金額和顧客看到的不同": {order(tea, 1), "price_changed"},
	} {
		_, err := c.price([]apigen.OrderLineInput{tc.line}, 0)
		var e *apierr.Error
		if !errors.As(err, &e) || e.Code != tc.code {
			t.Errorf("%s：預期 %s，實際 %v", name, tc.code, err)
		}
	}
}
