package order

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// 情境見 https://github.com/Alanwei0502/takotable/issues/186。

func totals(shares []Share) (totals []int) {
	for _, s := range shares {
		totals = append(totals, s.Total)
	}
	return totals
}

// wantSum 確認每一份加起來等於整桌，而且每一份都存得進帳單。
func wantSum(t *testing.T, c apigen.Charges, shares []Share) {
	t.Helper()
	var discount, service, total int
	for _, s := range shares {
		if s.Discount < 0 || s.ServiceCharge < 0 || s.ServiceCharge > s.Total || (s.Total == 0 && s.Discount == 0) {
			t.Errorf("%+v 拆出不合理的一份：%+v", c, s)
		}
		discount, service, total = discount+s.Discount, service+s.ServiceCharge, total+s.Total
	}
	if discount != discountOf(c) || service != c.ServiceCharge || total != c.Total {
		t.Errorf("加起來是折 %d、服務費 %d、總額 %d，整桌是 %+v", discount, service, total, c)
	}
}

func code(err error) string {
	var e *apierr.Error
	errors.As(err, &e)
	if e == nil {
		return ""
	}
	return e.Code
}

func TestSplitEvenly(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		total, parts int
		want         []int
	}{
		{100, 3, []int{34, 33, 33}}, {101, 3, []int{35, 33, 33}}, {100, 2, []int{50, 50}}, {2, 2, []int{1, 1}},
	} {
		charges := Charge(c.total, Discount{}, 0)
		shares, err := SplitEvenly(charges, c.parts)
		if err != nil || !slices.Equal(totals(shares), c.want) {
			t.Errorf("%d 元分 %d 份應該是 %v：%v %v", c.total, c.parts, c.want, totals(shares), err)
		}
		wantSum(t, charges, shares)
	}
	if _, err := SplitEvenly(Charge(2, Discount{}, 0), 3); code(err) != "split_too_many" {
		t.Errorf("2 元不能分成 3 份：%v", err)
	}
}

func TestSplitByItems(t *testing.T) {
	t.Parallel()
	noodles, tea, gone := uuid.New(), uuid.New(), uuid.New()
	orders := []apigen.Order{
		{Items: []apigen.OrderItem{{Id: noodles, UnitPrice: 100, Quantity: 3, CancelledQuantity: 1}}},
		{Items: []apigen.OrderItem{{Id: tea, UnitPrice: 50, Quantity: 1}, {Id: gone, UnitPrice: 80, Quantity: 1, CancelledQuantity: 1}}},
	}
	of := func(id uuid.UUID, n int) apigen.ShareItem { return apigen.ShareItem{ItemId: id, Quantity: n} }
	charges := Charge(Subtotal(orders), Discount{}, 10) // 250 + 25

	shares, err := SplitByItems(charges, orders, [][]apigen.ShareItem{{of(noodles, 1)}, {of(noodles, 1), of(tea, 1)}})
	if err != nil || !slices.Equal(totals(shares), []int{110, 165}) {
		t.Errorf("預期 110、165：%v %v", totals(shares), err)
	}

	for name, c := range map[string]struct {
		want string
		in   [][]apigen.ShareItem
	}{
		"還有沒分配的":   {"split_items", [][]apigen.ShareItem{{of(noodles, 1)}, {of(tea, 1)}}},
		"分配得太多":    {"split_items", [][]apigen.ShareItem{{of(noodles, 2)}, {of(noodles, 1), of(tea, 1)}}},
		"取消的品項":    {"split_items", [][]apigen.ShareItem{{of(noodles, 2)}, {of(tea, 1), of(gone, 1)}}},
		"不是這一桌的品項": {"split_items", [][]apigen.ShareItem{{of(noodles, 2)}, {of(tea, 1), of(uuid.New(), 1)}}},
		"有一份是空的":   {"split_share_empty", [][]apigen.ShareItem{{of(noodles, 2), of(tea, 1)}, {}}},
	} {
		if _, err := SplitByItems(charges, orders, c.in); code(err) != c.want {
			t.Errorf("%s：預期 %s，收到 %v", name, c.want, err)
		}
	}
}

// 各種金額、折扣、服務費與份數的組合，加起來都要剛好等於整桌的金額。
func TestSplitAlwaysAddsUp(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		name, n := "折扣", 2+random.IntN(19)
		var d Discount
		switch random.IntN(3) {
		case 1:
			percent := int32(1 + random.IntN(99))
			d = Discount{Name: &name, Percent: &percent}
		case 2:
			amount := int32(1 + random.IntN(500))
			d = Discount{Name: &name, Amount: &amount}
		}
		var items []apigen.OrderItem
		in := make([][]apigen.ShareItem, n)
		for i := range in {
			item := apigen.OrderItem{Id: uuid.New(), UnitPrice: 1 + random.IntN(1+random.IntN(300)), Quantity: 1}
			items = append(items, item)
			in[i] = []apigen.ShareItem{{ItemId: item.Id, Quantity: 1}}
		}
		orders := []apigen.Order{{Items: items}}
		c := Charge(Subtotal(orders), d, random.IntN(21))
		shares, err := SplitByItems(c, orders, in)
		if err != nil {
			t.Fatal(err)
		}
		wantSum(t, c, shares)
		if c.Total < n {
			continue
		}
		if shares, err = SplitEvenly(c, n); err != nil {
			t.Fatal(err)
		}
		wantSum(t, c, shares)
	}
}
