package order

// Charges 是一組客人或一張外帶訂單的應付金額。
type Charges struct {
	Subtotal, ServiceCharge, Total int
}

// Charge 由餐點的小計算出應付金額。畫面、結帳與 LINE Pay 都要用這一個，金額才會一致。
func Charge(subtotal, serviceChargePercent int) Charges {
	service := (subtotal*serviceChargePercent + 50) / 100 // 四捨五入到元
	return Charges{Subtotal: subtotal, ServiceCharge: service, Total: subtotal + service}
}
