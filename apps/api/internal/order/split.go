package order

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// Share 是拆帳後一份的金額。所有份加起來等於整桌的折扣、服務費與總額。
type Share struct {
	Discount, ServiceCharge, Total int
	Items                          map[uuid.UUID]int // 依品項拆時，每個訂單品項的份數
}

// SplitEvenly 把整桌的應付金額均分成 n 份，除不盡的元數放在第一份。
func SplitEvenly(c apigen.Charges, n int) ([]Share, error) {
	if c.Total < n { // 每一份至少 1 元
		return nil, &apierr.Error{Status: http.StatusBadRequest, Code: "split_too_many", Message: "the total is too small to split into this many shares"}
	}
	weights := make([]int, n)
	for i := range weights {
		weights[i] = 1
	}
	discounts, charges := prorate(discountOf(c), weights), prorate(c.ServiceCharge, weights)
	shares := make([]Share, n)
	for i := range shares {
		shares[i] = Share{Discount: discounts[i], ServiceCharge: charges[i], Total: c.Total / n}
	}
	shares[0].Total += c.Total % n
	return shares, nil
}

// SplitByItems 依每一份的餐點拆帳，折扣與服務費依小計的比例分攤。沒有取消的餐點要剛好分完。
func SplitByItems(c apigen.Charges, orders []apigen.Order, in [][]apigen.ShareItem) ([]Share, error) {
	left, price := map[uuid.UUID]int{}, map[uuid.UUID]int{}
	for _, o := range orders {
		for _, i := range o.Items {
			if n := i.Quantity - i.CancelledQuantity; n > 0 {
				left[i.Id], price[i.Id] = n, i.UnitPrice
			}
		}
	}
	mismatch := &apierr.Error{Status: http.StatusBadRequest, Code: "split_items", Message: "every item must be assigned to exactly one share"}
	shares, subtotals := make([]Share, len(in)), make([]int, len(in))
	for i, items := range in {
		shares[i].Items = map[uuid.UUID]int{}
		for _, item := range items {
			if left[item.ItemId] < item.Quantity { // 不是這一桌的品項是 0
				return nil, mismatch
			}
			left[item.ItemId] -= item.Quantity
			shares[i].Items[item.ItemId] += item.Quantity
			subtotals[i] += item.Quantity * price[item.ItemId]
		}
		if subtotals[i] == 0 {
			return nil, &apierr.Error{Status: http.StatusBadRequest, Code: "split_share_empty", Message: "every share must have something to pay"}
		}
	}
	for _, n := range left {
		if n > 0 {
			return nil, mismatch
		}
	}
	discounts, charges := prorate(discountOf(c), subtotals), prorate(c.ServiceCharge, subtotals)
	for i := range shares {
		shares[i].Discount, shares[i].ServiceCharge = discounts[i], charges[i]
		shares[i].Total = subtotals[i] - discounts[i] + charges[i]
	}
	return shares, nil
}

func discountOf(c apigen.Charges) int {
	if c.Discount == nil {
		return 0
	}
	return c.Discount.Amount
}

// prorate 依比例分攤 amount，捨去後剩下的從第一份開始各補 1 元。
// 不全部補在第一份：折扣的餘數可能比第一份的小計還多，應付金額會變成負數。
func prorate(amount int, weights []int) []int {
	sum := 0
	for _, w := range weights {
		sum += w
	}
	parts, rest := make([]int, len(weights)), amount
	for i, w := range weights {
		parts[i] = amount * w / sum
		rest -= parts[i]
	}
	for i := range rest {
		parts[i]++
	}
	return parts
}

// SharesOf 列出來客目前拆成的每一份，沒有拆帳時是空的。
func SharesOf(ctx context.Context, q *dbgen.Queries, visitID uuid.UUID) ([]apigen.BillShare, error) {
	rows, err := q.ListBillShares(ctx, visitID)
	if err != nil {
		return nil, fmt.Errorf("查詢拆帳失敗：%w", err)
	}
	shares, ids, index := make([]apigen.BillShare, 0, len(rows)), make([]uuid.UUID, 0, len(rows)), map[uuid.UUID]int{}
	for i, r := range rows {
		ids, index[r.ID] = append(ids, r.ID), i
		shares = append(shares, apigen.BillShare{Id: r.ID, Number: int(r.Number), Total: int(r.Total), Paid: r.Paid, Items: []apigen.ShareItem{}})
	}
	items, err := q.ListBillShareItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("查詢拆帳的品項失敗：%w", err)
	}
	for _, i := range items {
		s := &shares[index[i.ShareID]]
		s.Items = append(s.Items, apigen.ShareItem{ItemId: i.OrderItemID, Quantity: int(i.Quantity)})
	}
	return shares, nil
}
