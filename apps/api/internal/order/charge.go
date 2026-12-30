package order

import "github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"

// Discount 是已經套用的折扣，欄位和資料表的相同。Name 是 nil 代表沒有折扣。
type Discount struct {
	Name            *string
	Percent, Amount *int32
}

// Charge 由餐點的小計算出應付金額。畫面、結帳與 LINE Pay 都要用這一個，金額才會一致。
func Charge(subtotal int, d Discount, serviceChargePercent int) apigen.Charges {
	c := apigen.Charges{Subtotal: subtotal, ServiceChargePercent: serviceChargePercent}
	rest := subtotal
	if d.Name != nil {
		c.Discount = &apigen.AppliedDiscount{Name: *d.Name, Amount: d.of(subtotal)}
		rest -= c.Discount.Amount
	}
	c.ServiceCharge = percentOf(rest, serviceChargePercent)
	c.Total = rest + c.ServiceCharge
	return c
}

// of 是小計為 subtotal 時折多少元，不會超過小計。
func (d Discount) of(subtotal int) int {
	if d.Percent != nil {
		return percentOf(subtotal, int(*d.Percent))
	}
	return min(int(*d.Amount), subtotal)
}

// percentOf 四捨五入到元。
func percentOf(amount, percent int) int { return (amount*percent + 50) / 100 }
