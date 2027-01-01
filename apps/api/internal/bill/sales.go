package bill

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
)

// salesMethods 是付款方式的順序，和「帳單」頁相同；自訂的排在後面，依名稱排序。
var salesMethods = []dbgen.PaymentMethod{dbgen.PaymentMethodCash, dbgen.PaymentMethodCard, dbgen.PaymentMethodLinePay}

// GetSales 統計門市最近的營業額與熱銷餐點，給店長與管理者在後台看。
func (h *Handler) GetSales(ctx context.Context, req apigen.GetSalesRequestObject) (apigen.GetSalesResponseObject, error) {
	var res apigen.Sales
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) (err error) {
		zone, err := time.LoadLocation(l.Timezone)
		if err != nil {
			return fmt.Errorf("門市 %s 的時區不正確：%w", l.ID, err)
		}
		res, err = sales(ctx, dbgen.New(tx), l, h.now().In(zone), int(req.Params.Days))
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.GetSales200JSONResponse(res), nil
}

// sales 統計包含 now 當天在內的 days 天。now 要是門市當地的時間。
func sales(ctx context.Context, q *dbgen.Queries, l dbgen.Location, now time.Time, days int) (apigen.Sales, error) {
	res := apigen.Sales{Days: make([]apigen.SalesDay, days), Methods: []apigen.SalesMethod{}, Items: []apigen.SalesItem{}}
	y, m, d := now.Date()
	// 直接算日期，不用加減 24 小時：日光節約時間換日的那天不是 24 小時。
	midnight := func(offset int) time.Time { return time.Date(y, m, d+offset, 0, 0, 0, 0, now.Location()) }
	from, until := midnight(1-days), midnight(1)

	index := make(map[string]int, days)
	for i := range res.Days {
		date := midnight(1 - days + i)
		res.Days[i].Date = openapi_types.Date{Time: date}
		index[date.Format(time.DateOnly)] = i
	}

	rows, err := q.SumSalesByDay(ctx, dbgen.SumSalesByDayParams{TimeZone: l.Timezone, LocationID: l.ID, FromTime: from, UntilTime: until})
	if err != nil {
		return res, fmt.Errorf("統計營業額失敗：%w", err)
	}
	byMethod, byName := make(map[dbgen.PaymentMethod]int), make(map[string]int)
	for _, r := range rows {
		day := &res.Days[index[r.Day.Time.Format(time.DateOnly)]]
		day.Total += int(r.Total)
		day.BillCount += int(r.BillCount)
		res.Total += int(r.Total)
		res.ServiceCharge += int(r.ServiceCharge)
		res.Discount += int(r.Discount)
		res.BillCount += int(r.BillCount)
		if r.MethodName != nil {
			byName[*r.MethodName] += int(r.Total)
		} else {
			byMethod[r.Method] += int(r.Total)
		}
	}
	for _, method := range salesMethods {
		if total := byMethod[method]; total > 0 {
			res.Methods = append(res.Methods, apigen.SalesMethod{Method: apigen.PaymentMethod(method), Total: total})
		}
	}

	for _, name := range slices.Sorted(maps.Keys(byName)) {
		if byName[name] > 0 {
			res.Methods = append(res.Methods, apigen.SalesMethod{Method: apigen.PaymentMethodOther, MethodName: &name, Total: byName[name]})
		}
	}

	previous, err := q.SumSales(ctx, dbgen.SumSalesParams{LocationID: l.ID, FromTime: midnight(1 - 2*days), UntilTime: now.AddDate(0, 0, -days)})
	if err != nil {
		return res, fmt.Errorf("統計前一段期間的營業額失敗：%w", err)
	}
	res.PreviousTotal = int(previous)

	items, err := q.ListTopItems(ctx, dbgen.ListTopItemsParams{LocationID: l.ID, FromTime: from, UntilTime: until})
	if err != nil {
		return res, fmt.Errorf("統計熱銷餐點失敗：%w", err)
	}
	for _, i := range items {
		res.Items = append(res.Items, apigen.SalesItem{Name: i.Name, Quantity: int(i.Quantity), Total: int(i.Total)})
	}
	return res, nil
}
