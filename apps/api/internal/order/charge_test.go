package order_test

import (
	"testing"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/order"
)

func TestCharge(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		subtotal, percent int
		want              order.Charges
	}{
		"不收服務費":      {180, 0, order.Charges{Subtotal: 180, Total: 180}},
		"加收一成":       {180, 10, order.Charges{Subtotal: 180, ServiceCharge: 18, Total: 198}},
		"剛好一半時進位":    {45, 10, order.Charges{Subtotal: 45, ServiceCharge: 5, Total: 50}},
		"不到一半時捨去":    {44, 10, order.Charges{Subtotal: 44, ServiceCharge: 4, Total: 48}},
		"沒有金額就沒有服務費": {0, 10, order.Charges{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := order.Charge(c.subtotal, c.percent); got != c.want {
				t.Errorf("預期 %+v，收到 %+v", c.want, got)
			}
		})
	}
}
