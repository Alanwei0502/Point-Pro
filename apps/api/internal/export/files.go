package export

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/bill"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/sheet"
)

var files = []file{
	{
		name: "帳單.csv", about: "一列一張，包含作廢的。加總營業額時要排除作廢的",
		header: append(slices.Clone(bill.ExportHeader), "對照編號"), write: writeBills,
	},
	{
		name: "訂單.csv", about: "一列一道餐點。套餐的金額寫在套餐那一列，裡面的每一道是 0 元",
		header: []string{"門市", "點餐時間", "訂單號碼", "桌號或外帶", "稱呼", "所屬套餐", "餐點", "選項", "單價", "數量", "取消數量", "備註", "點餐的店員", "對照編號"},
		write:  writeOrders,
	},
	{
		name: "線上付款.csv", about: "每一次 LINE Pay 付款，包含沒有完成的",
		header: []string{"門市", "建立時間", "更新時間", "交易編號", "金額", "狀態", "收款人", "對照編號"}, write: writeLinePayments,
	},
	{
		name: "現金清點.csv", about: "每一次清點應有與實際的金額",
		header: []string{"門市", "清點時間", "從什麼時候開始算", "開始的金額", "收到的現金", "應有", "實際", "差額", "留在錢櫃", "備註", "清點的人", "已重新清點"}, write: writeCashCounts,
	},
	{
		name: "訂位.csv", about: "一列一筆，包含取消與未到的",
		header: []string{"門市", "時間", "人數", "姓名", "電話", "Email", "備註", "狀態", "桌號", "建立時間", "對照編號"}, write: writeReservations,
	},
	{
		name: "線上外帶.csv", about: "顧客在網站上點的外帶，包含沒有付款的",
		header: []string{"門市", "取餐時間", "訂單號碼", "稱呼", "電話", "金額", "狀態", "取消原因", "建立時間", "對照編號"}, write: writeTakeouts,
	},
	{
		name: "候位.csv", about: "一列一組。稱呼與電話在結束候位時就清除",
		header: []string{"門市", "登記時間", "號碼", "人數", "稱呼", "電話", "叫號時間", "結束時間", "狀態", "對照編號"}, write: writeWaitlist,
	},
	{
		name: "菜單.csv", about: "餐點、選項與套餐的內容。選項與套餐的價格是加價",
		header: []string{"分類", "出餐區", "餐點", "類別", "群組", "選幾個", "名稱", "價格", "說明", "圖片網址"}, write: writeMenu,
	},
	{
		name: "門市設定.csv", about: "營業時間、桌位、折扣、付款方式、出單機與供應狀態",
		header: []string{"門市", "種類", "項目", "內容"}, write: writeSettings,
	},
	{
		name: "成員.csv", about: "名稱、角色與所屬門市",
		header: []string{"名稱", "角色", "員工編號", "門市", "加入時間"}, write: writeMembers,
	},
	{
		name: "操作紀錄.csv", about: "誰在什麼時候做了什麼",
		header: []string{"時間", "操作的人", "操作", "內容"}, write: writeActivity,
	},
}

func writeBills(ctx context.Context, s *source, w *csv.Writer) error {
	return s.eachLocationBatch(func(l location, from, until time.Time) error {
		rows, err := s.q.ListBills(ctx, dbgen.ListBillsParams{LocationID: l.ID, FromTime: from, UntilTime: until})
		if err != nil {
			return err
		}
		for _, r := range slices.Backward(rows) {
			if err := w.Write(append(bill.ExportRow(l.Name, l.zone, r), reference(r.VisitID, r.OrderID))); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeOrders(ctx context.Context, s *source, w *csv.Writer) error {
	return s.eachLocationBatch(func(l location, from, until time.Time) error {
		rows, err := s.q.ListExportOrderItems(ctx, dbgen.ListExportOrderItemsParams{LocationID: l.ID, FromTime: from, UntilTime: until})
		if err != nil {
			return err
		}
		for _, r := range rows {
			options, err := optionsText(r.Options)
			if err != nil {
				return err
			}
			where, ref := "外帶", r.OrderID.String()
			if r.VisitID != nil {
				where, ref = "內用 "+strings.Join(r.TableNames, "、"), r.VisitID.String()
			}
			if err := w.Write([]string{
				sheet.Text(l.Name), l.minute(r.CreatedAt), number(r.Number), where, optional(r.CustomerName), optional(r.SetName),
				sheet.Text(r.Name), options, number(r.UnitPrice), number(r.Quantity), number(r.CancelledQuantity), sheet.Text(r.Note),
				optional(r.PlacedBy), ref,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

var paymentStates = map[dbgen.LinePaymentStatus]string{
	dbgen.LinePaymentStatusPending:    "等待付款",
	dbgen.LinePaymentStatusConfirming: "確認中",
	dbgen.LinePaymentStatusPaid:       "已付款",
	dbgen.LinePaymentStatusFailed:     "未完成",
	dbgen.LinePaymentStatusRefunding:  "退款中",
	dbgen.LinePaymentStatusRefunded:   "已退款",
}

func writeLinePayments(ctx context.Context, s *source, w *csv.Writer) error {
	rows, err := s.q.ListExportLinePayments(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		l := s.byID[r.LocationID]
		if err := w.Write([]string{
			sheet.Text(l.Name), l.minute(r.CreatedAt), l.minute(r.UpdatedAt), sheet.Text(strconv.FormatInt(r.TransactionID, 10)), number(r.Total),
			translated(paymentStates, r.Status), optional(r.Cashier), reference(r.VisitID, r.OrderID, r.TakeoutOrderID),
		}); err != nil {
			return err
		}
	}
	return nil
}

func writeCashCounts(ctx context.Context, s *source, w *csv.Writer) error {
	rows, err := s.q.ListExportCashCounts(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		l, expected := s.byID[r.LocationID], r.Opening+r.Received
		replaced := ""
		if r.ReplacedAt != nil {
			replaced = "已重新清點"
		}
		if err := w.Write([]string{
			sheet.Text(l.Name), l.minute(r.CountedAt), l.minute(r.Since), number(r.Opening), number(r.Received), number(expected),
			number(r.Counted), number(r.Counted - expected), number(r.Closing), sheet.Text(r.Note), sheet.Text(r.CountedBy), replaced,
		}); err != nil {
			return err
		}
	}
	return nil
}

var reservationStates = map[dbgen.ReservationStatus]string{
	dbgen.ReservationStatusConfirmed: "等待中",
	dbgen.ReservationStatusSeated:    "已入座",
	dbgen.ReservationStatusCancelled: "已取消",
	dbgen.ReservationStatusNoShow:    "未到",
}

func writeReservations(ctx context.Context, s *source, w *csv.Writer) error {
	rows, err := s.q.ListExportReservations(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		l, visit := s.byID[r.LocationID], ""
		if r.VisitID != uuid.Nil {
			visit = r.VisitID.String()
		}
		if err := w.Write([]string{
			sheet.Text(l.Name), l.minute(r.StartsAt), number(r.PartySize), sheet.Text(r.GuestName), sheet.Text(r.GuestPhone), optional(r.GuestEmail),
			sheet.Text(r.Note), translated(reservationStates, r.Status), sheet.Text(strings.Join(r.TableNames, "、")), l.minute(r.CreatedAt), visit,
		}); err != nil {
			return err
		}
	}
	return nil
}

func writeTakeouts(ctx context.Context, s *source, w *csv.Writer) error {
	rows, err := s.q.ListExportTakeouts(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		l, orderNumber := s.byID[r.LocationID], ""
		if r.Number != nil {
			orderNumber = number(*r.Number)
		}
		if err := w.Write([]string{
			sheet.Text(l.Name), l.minute(r.PickupAt), orderNumber, sheet.Text(r.Name), sheet.Text(r.Phone), number(r.Total),
			takeoutState(r), sheet.Text(r.CancelReason), l.minute(r.CreatedAt), reference(r.OrderID),
		}); err != nil {
			return err
		}
	}
	return nil
}

func takeoutState(r dbgen.ListExportTakeoutsRow) string {
	switch {
	case r.Cancelled:
		return "已取消"
	case r.OrderID == nil && r.Held:
		return "等待付款"
	case r.OrderID == nil:
		return "沒有付款"
	case r.AwaitingPickup:
		return "還沒取餐"
	default:
		return "已取餐"
	}
}

func writeWaitlist(ctx context.Context, s *source, w *csv.Writer) error {
	rows, err := s.q.ListExportWaitlist(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		state := "等待中"
		switch {
		case r.VisitID != nil:
			state = "已入座"
		case r.ClosedAt != nil:
			state = "沒有入座"
		}
		l := s.byID[r.LocationID]
		if err := w.Write([]string{
			sheet.Text(l.Name), l.minute(r.CreatedAt), number(r.Number), number(r.PartySize), sheet.Text(r.GuestName), sheet.Text(r.GuestPhone),
			l.minuteOrEmpty(r.CalledAt), l.minuteOrEmpty(r.ClosedAt), state, reference(r.VisitID),
		}); err != nil {
			return err
		}
	}
	return nil
}

func writeMenu(ctx context.Context, s *source, w *csv.Writer) error {
	full, err := menu.Load(ctx, s.tx, s.images)
	if err != nil {
		return err
	}
	stations, err := s.q.ListStations(ctx)
	if err != nil {
		return err
	}
	presets, err := s.q.ListOptionGroupPresets(ctx)
	if err != nil {
		return err
	}
	stationNames := map[uuid.UUID]string{}
	for _, station := range stations {
		stationNames[station.ID] = station.Name
	}
	itemNames := map[uuid.UUID]string{}
	for _, c := range full.Categories {
		for _, i := range c.Items {
			itemNames[i.Id] = i.Name
		}
	}

	var rows [][]string
	for _, c := range full.Categories {
		station := ""
		if c.StationId != nil {
			station = stationNames[*c.StationId]
		}
		if len(c.Items) == 0 {
			rows = append(rows, []string{sheet.Text(c.Name), sheet.Text(station), "", "分類", "", "", "", "", "", ""})
		}
		for _, i := range c.Items {
			row := func(kind, group, pick, name string, price int, description, image string) {
				rows = append(rows, []string{
					sheet.Text(c.Name), sheet.Text(station), sheet.Text(i.Name), kind, sheet.Text(group), pick, sheet.Text(name),
					strconv.Itoa(price), sheet.Text(description), image,
				})
			}
			image := ""
			if i.ImageUrl != nil {
				image = *i.ImageUrl
			}
			row("餐點", "", "", i.Name, i.Price, i.Description, image)
			for _, g := range i.OptionGroups {
				for _, o := range g.Options {
					row("選項", g.Name, pickText(g.MinSelect, g.MaxSelect), o.Name, o.PriceDelta, "", "")
				}
			}
			for _, g := range i.SetGroups {
				for _, choice := range g.Choices {
					row("套餐內容", g.Name, pickText(g.Count, g.Count), itemNames[choice.ItemId], choice.PriceDelta, "", "")
				}
			}
		}
	}
	for _, p := range presets {
		var options []apigen.PresetOption
		if err := json.Unmarshal(p.Options, &options); err != nil {
			return fmt.Errorf("常用選項群組 %s 的內容不正確：%w", p.ID, err)
		}
		for _, o := range options {
			rows = append(rows, []string{
				"", "", "", "常用選項群組", sheet.Text(p.Name), pickText(int(p.MinSelect), int(p.MaxSelect)), sheet.Text(o.Name), strconv.Itoa(o.PriceDelta), "", "",
			})
		}
	}
	return w.WriteAll(rows)
}

func pickText(least, most int) string {
	if least == most {
		return fmt.Sprintf("%d 個", least)
	}
	return fmt.Sprintf("%d 到 %d 個", least, most)
}

func writeSettings(ctx context.Context, s *source, w *csv.Writer) error {
	rows, err := s.q.ListExportSettings(ctx)
	if err != nil {
		return err
	}
	for _, l := range s.locations {
		takeout := "不開放"
		if l.TakeoutEnabled {
			takeout = "開放"
		}
		write := func(kind, name, value string) error {
			return w.Write([]string{sheet.Text(l.Name), kind, sheet.Text(name), sheet.Text(value)})
		}
		for _, basic := range [][2]string{
			{"網址代稱", l.Slug},
			{"時區", l.Timezone},
			{"訂位時段間隔（分鐘）", number(l.SlotMinutes)},
			{"用餐時間（分鐘）", number(l.DiningMinutes)},
			{"最遠可以訂幾天後", number(l.BookingDays)},
			{"服務費（%）", number(l.ServiceChargePercent)},
			{"錢櫃零用金", number(l.CashFloat)},
			{"線上外帶", takeout},
			{"線上外帶最快幾分鐘取餐", number(l.TakeoutLeadMinutes)},
			{"線上外帶每個時間幾張", number(l.TakeoutPerTime)},
		} {
			if err := write("基本設定", basic[0], basic[1]); err != nil {
				return err
			}
		}
		for _, r := range rows {
			if r.LocationID != l.ID {
				continue
			}
			if err := write(r.Kind, r.Name, r.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeMembers(ctx context.Context, s *source, w *csv.Writer) error {
	rows, err := s.q.ListExportMembers(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		locations := strings.Join(r.LocationNames, "、")
		if r.Role == dbgen.MemberRoleAdmin {
			locations = "全部"
		}
		if err := w.Write([]string{
			sheet.Text(r.DisplayName), translated(roleNames, string(r.Role)), optional(r.EmployeeNumber), sheet.Text(locations),
			r.CreatedAt.In(s.zone).Format("2006-01-02 15:04"),
		}); err != nil {
			return err
		}
	}
	return nil
}

func writeActivity(ctx context.Context, s *source, w *csv.Writer) error {
	return s.eachBatch(func(from, until time.Time) error {
		rows, err := s.q.ListExportAuditLogs(ctx, dbgen.ListExportAuditLogsParams{FromTime: from, UntilTime: until})
		if err != nil {
			return err
		}
		for _, r := range rows {
			detail, err := activityDetail(r.Action, r.Detail)
			if err != nil {
				return err
			}
			if err := w.Write([]string{
				r.CreatedAt.In(s.zone).Format("2006-01-02 15:04:05"), sheet.Text(r.ActorName), activityName(r.Action), sheet.Text(detail),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func optionsText(raw []byte) (string, error) {
	var options []apigen.OrderItemOption
	if err := json.Unmarshal(raw, &options); err != nil {
		return "", fmt.Errorf("訂單的選項不正確：%w", err)
	}
	texts := make([]string, 0, len(options))
	for _, o := range options {
		text := o.Group + "：" + o.Name
		if o.PriceDelta != 0 {
			text += fmt.Sprintf("（%+d）", o.PriceDelta)
		}
		texts = append(texts, text)
	}
	return sheet.Text(strings.Join(texts, "、")), nil
}

func reference(ids ...*uuid.UUID) string {
	for _, id := range ids {
		if id != nil {
			return id.String()
		}
	}
	return ""
}

func optional(text *string) string {
	if text == nil {
		return ""
	}
	return sheet.Text(*text)
}

func number(n int32) string { return strconv.Itoa(int(n)) }
