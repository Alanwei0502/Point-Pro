package order_test

import (
	"reflect"
	"testing"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
)

func TestCharge(t *testing.T) {
	t.Parallel()
	name := "折扣"
	none := order.Discount{}
	percent := func(p int32) order.Discount { return order.Discount{Name: &name, Percent: &p} }
	amount := func(a int32) order.Discount { return order.Discount{Name: &name, Amount: &a} }
	for title, c := range map[string]struct {
		subtotal                 int
		discount                 order.Discount
		service                  int
		wantOff, wantFee, wantTo int
	}{
		"沒有折扣與服務費":       {180, none, 0, 0, 0, 180},
		"加收一成":           {180, none, 10, 0, 18, 198},
		"服務費剛好一半時進位":     {45, none, 10, 0, 5, 50},
		"服務費不到一半時捨去":     {44, none, 10, 0, 4, 48},
		"沒有金額就沒有服務費":     {0, none, 10, 0, 0, 0},
		"九折":             {180, percent(10), 0, 18, 0, 162},
		"折抵金額":           {180, amount(100), 0, 100, 0, 80},
		"服務費用折扣後的金額計算":   {180, percent(10), 10, 18, 16, 178},
		"百分比折扣四捨五入":      {45, percent(10), 0, 5, 0, 40},
		"折抵不會超過小計":       {60, amount(100), 10, 60, 0, 0},
		"還沒點餐時套用折扣不會變負數": {0, amount(100), 10, 0, 0, 0},
	} {
		t.Run(title, func(t *testing.T) {
			want := apigen.Charges{Subtotal: c.subtotal, ServiceChargePercent: c.service, ServiceCharge: c.wantFee, Total: c.wantTo}
			if c.discount.Name != nil {
				want.Discount = &apigen.AppliedDiscount{Name: name, Amount: c.wantOff}
			}
			if got := order.Charge(c.subtotal, c.discount, c.service); !reflect.DeepEqual(got, want) {
				t.Errorf("預期 %+v，收到 %+v", want, got)
			}
		})
	}
}
