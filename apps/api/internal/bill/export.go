package bill

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/sheet"
)

// 一季最多 92 天。
const maxExportDays = 92

var ExportHeader = []string{"門市", "營業日", "付款時間", "桌號或外帶", "小計", "折扣名稱", "折扣", "服務費", "總額", "付款方式", "收款人", "作廢", "離線收銀"}

// ExportSales 下載一段期間的帳單明細，給會計或自己分析。
func (h *Handler) ExportSales(ctx context.Context, req apigen.ExportSalesRequestObject) (apigen.ExportSalesResponseObject, error) {
	first, last := req.Params.From.Time, req.Params.Until.Time
	if last.Before(first) {
		return nil, &apierr.Error{Status: http.StatusBadRequest, Code: "date_range_invalid", Message: "until is before from"}
	}
	if !last.Before(first.AddDate(0, 0, maxExportDays)) {
		return nil, &apierr.Error{Status: http.StatusBadRequest, Code: "date_range_too_long", Message: "the range is longer than 92 days"}
	}
	var location string
	var zone *time.Location
	var bills []dbgen.ListBillsRow
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) (err error) {
		if zone, err = time.LoadLocation(l.Timezone); err != nil {
			return fmt.Errorf("門市 %s 的時區不正確：%w", l.ID, err)
		}
		location = l.Name
		midnight := func(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, zone) }
		bills, err = dbgen.New(tx).ListBills(ctx, dbgen.ListBillsParams{LocationID: l.ID, FromTime: midnight(first), UntilTime: midnight(last.AddDate(0, 0, 1))})
		if err != nil {
			return fmt.Errorf("查詢帳單失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	w, err := sheet.NewWriter(&out, ExportHeader...)
	if err != nil {
		return nil, err
	}
	for _, b := range slices.Backward(bills) {
		if err := w.Write(ExportRow(location, zone, b)); err != nil {
			return nil, fmt.Errorf("產生 CSV 失敗：%w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("產生 CSV 失敗：%w", err)
	}
	return apigen.ExportSales200TextcsvResponse{Body: &out, ContentLength: int64(out.Len())}, nil
}

func ExportRow(location string, zone *time.Location, b dbgen.ListBillsRow) []string {
	// 前面加上內用或外帶。只寫桌號的話，試算表會把 1-2 變成 1 月 2 日。
	where := "內用 " + strings.Join(b.TableNames, "、")
	if b.ShareNumber != nil {
		where += fmt.Sprintf("（%d／%d）", *b.ShareNumber, *b.ShareParts)
	}
	if b.OrderNumber != nil {
		where = fmt.Sprintf("外帶 #%d", *b.OrderNumber)
	}
	paidAt := b.PaidAt
	if b.ReceivedAt != nil {
		paidAt = *b.ReceivedAt // 補登的用實際收款的時間
	}
	var discount, cashier, voided, offline string
	if b.DiscountName != nil {
		discount = *b.DiscountName
	}
	if b.Cashier != nil { // 顧客用手機付 LINE Pay 時沒有
		cashier = *b.Cashier
	}
	if b.VoidedAt != nil {
		voided = "作廢"
	}
	if b.Offline {
		offline = "離線"
	}
	amount := func(n int32) string { return strconv.Itoa(int(n)) }
	return []string{
		sheet.Text(location), b.SoldAt.In(zone).Format(time.DateOnly), paidAt.In(zone).Format("2006-01-02 15:04"), where,
		amount(b.Total - b.ServiceCharge + b.Discount), sheet.Text(discount), amount(b.Discount), amount(b.ServiceCharge), amount(b.Total),
		sheet.Text(methodText(b.Method, b.MethodName)), sheet.Text(cashier), voided, offline,
	}
}
