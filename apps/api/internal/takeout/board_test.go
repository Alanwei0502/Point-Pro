package takeout_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/233。

func (f openShop) board(t *testing.T, enabled bool) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("PUT", main+"/pickup-board", apigen.PickupBoardSetting{Enabled: enabled}))
}

// counter 是店員在櫃台點的外帶：兩份鮭魚。
func (f openShop) counter(t *testing.T) apigen.Order {
	t.Helper()
	id := apitest.Want[apigen.Created](t, f.API, http.StatusCreated, manage("POST", main+"/orders", apigen.TakeoutOrderInput{
		RequestId: uuid.New(), CustomerName: "林先生", ExpectedTotal: 120,
		Items: []apigen.OrderLineInput{{ItemId: f.salmon, OptionIds: []uuid.UUID{}, Quantity: 2}},
	})).Id
	o := f.listed(t, id)
	if o == nil {
		t.Fatal("剛成立的外帶要在待出餐")
	}
	return *o
}

// listed 是待出餐裡的一張訂單，不在清單裡是 nil。
func (f openShop) listed(t *testing.T, id uuid.UUID) *apigen.Order {
	t.Helper()
	for _, o := range f.orders(t) {
		if o.Id == id {
			return &o
		}
	}
	return nil
}

func (f openShop) checkout(t *testing.T, order uuid.UUID, total int) {
	t.Helper()
	apitest.Want[any](t, f.API, http.StatusCreated, manage("POST", main+"/orders/"+order.String()+"/checkout", apigen.CheckoutInput{
		Method: apigen.CheckoutInputMethodCash, ExpectedTotal: total,
	}))
}

func (f openShop) cancelItem(t *testing.T, order uuid.UUID, quantity int) {
	t.Helper()
	item := f.listed(t, order).Items[0]
	apitest.Want[any](t, f.API, http.StatusNoContent, manage("POST", main+"/order-items/"+item.Id.String()+"/cancel", apigen.CancelInput{
		Version: item.Version, Quantity: quantity,
	}))
}

func TestPickupBoard(t *testing.T) {
	t.Parallel()
	f := setupOpen(t, 5)

	t.Run("預設關閉：店員點的外帶，付清而且做完就離開", func(t *testing.T) {
		if s := apitest.Want[apigen.PickupBoardSetting](t, f.API, http.StatusOK, manage("GET", main+"/pickup-board", nil)); s.Enabled {
			t.Error("預設應該關閉")
		}
		o := f.counter(t)
		if o.AwaitingPickup {
			t.Error("沒有使用叫號，就沒有取餐這一步")
		}
		f.checkout(t, o.Id, 120)
		f.serve(t, o.Items[0], 2)
		if f.listed(t, o.Id) != nil {
			t.Error("付清而且做完，應該離開待出餐")
		}
		apitest.Want[any](t, f.API, http.StatusNoContent, pickUp(o.Id)) // 沒有這一步的，按了也不會怎樣
	})

	before := f.counter(t)
	f.board(t, true)
	if s := apitest.Want[apigen.PickupBoardSetting](t, f.API, http.StatusOK, manage("GET", main+"/pickup-board", nil)); !s.Enabled {
		t.Fatal("設定沒有存起來")
	}

	t.Run("打開之前成立的訂單不受影響", func(t *testing.T) {
		if f.listed(t, before.Id).AwaitingPickup {
			t.Error("已經成立的訂單不應該多出取餐這一步")
		}
		f.cancelItem(t, before.Id, 2)
	})

	t.Run("先付款的做完後留著，按已取餐才離開", func(t *testing.T) {
		o := f.counter(t)
		if !o.AwaitingPickup {
			t.Fatal("要等客人來拿")
		}
		f.checkout(t, o.Id, 120)
		f.serve(t, o.Items[0], 1)
		apitest.WantError(t, f.API, http.StatusConflict, "order_not_ready", pickUp(o.Id))
		f.serve(t, f.listed(t, o.Id).Items[0], 2)
		if l := f.listed(t, o.Id); l == nil || !l.AwaitingPickup {
			t.Fatalf("做完了還沒有人來拿，要留在待出餐：%+v", l)
		}
		for _, code := range f.Together(t, "orders", pickUp(o.Id), pickUp(o.Id)) {
			if code != http.StatusNoContent {
				t.Errorf("兩位店員都應該成功，實際 %d", code)
			}
		}
		if f.listed(t, o.Id) != nil {
			t.Error("取餐之後應該離開待出餐")
		}
	})

	t.Run("先取餐、後付款：不再叫號，但付清之前還找得到", func(t *testing.T) {
		o := f.counter(t)
		f.serve(t, o.Items[0], 2)
		apitest.Want[any](t, f.API, http.StatusNoContent, pickUp(o.Id))
		if l := f.listed(t, o.Id); l == nil || l.AwaitingPickup {
			t.Fatalf("還沒付款要留著，而且不再叫號：%+v", l)
		}
		f.checkout(t, o.Id, 120)
		if f.listed(t, o.Id) != nil {
			t.Error("付清之後應該離開")
		}
	})

	t.Run("取消一份還要叫號，整張取消就不用", func(t *testing.T) {
		o := f.counter(t)
		f.cancelItem(t, o.Id, 1)
		if l := f.listed(t, o.Id); l == nil || !l.AwaitingPickup {
			t.Fatalf("還有一份要拿：%+v", l)
		}
		f.cancelItem(t, o.Id, 1)
		if l := f.listed(t, o.Id); l != nil {
			t.Errorf("全部取消之後應該離開：%+v", l)
		}
	})

	t.Run("關閉之後，還在等的仍然要按已取餐，新的不用", func(t *testing.T) {
		waiting := f.counter(t)
		f.board(t, false)
		if !f.listed(t, waiting.Id).AwaitingPickup {
			t.Error("已經成立的訂單不受影響")
		}
		if f.counter(t).AwaitingPickup {
			t.Error("關閉之後的新訂單沒有取餐這一步")
		}
		f.board(t, true)
	})

	t.Run("裝置知道要不要顯示看板", func(t *testing.T) {
		device := apitest.Want[apigen.DeviceCredential](t, f.API, http.StatusCreated, manage("POST", main+"/devices", apigen.DeviceInput{Name: "電視"})).Token
		shown := func() bool {
			return apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: device}).PickupBoard
		}
		if !shown() {
			t.Error("已經打開")
		}
		f.board(t, false)
		if shown() {
			t.Error("已經關閉")
		}
	})

	t.Run("別的品牌不能看也不能改", func(t *testing.T) {
		for _, r := range []apitest.Request{manage("GET", main+"/pickup-board", nil), manage("PUT", main+"/pickup-board", apigen.PickupBoardSetting{Enabled: true})} {
			r.As = ben
			apitest.WantError(t, f.API, http.StatusNotFound, "not_found", r)
		}
	})
}
