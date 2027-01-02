package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// 拍下桌上 QR code 的人，在別的地方也能送單，所以限制每組來客自己送的張數。
// 20 個人同桌、每人各送一張也不會碰到；真的碰到時店員可以代點。
const (
	guestOrderLimit  = 30
	guestOrderWindow = 10 * time.Minute
)

func loadCatalog(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) (catalog, error) {
	c := catalog{
		items: map[uuid.UUID]dbgen.MenuItem{}, groups: map[uuid.UUID][]dbgen.OptionGroup{},
		options: map[uuid.UUID][]dbgen.Option{}, setGroups: map[uuid.UUID][]dbgen.SetGroup{},
		setChoices: map[uuid.UUID][]dbgen.SetChoice{}, unavailable: map[uuid.UUID]bool{},
	}
	items, err := q.ListMenuItems(ctx)
	if err != nil {
		return c, fmt.Errorf("查詢餐點失敗：%w", err)
	}
	groups, err := q.ListOptionGroups(ctx)
	if err != nil {
		return c, fmt.Errorf("查詢選項群組失敗：%w", err)
	}
	options, err := q.ListOptions(ctx)
	if err != nil {
		return c, fmt.Errorf("查詢選項失敗：%w", err)
	}
	setGroups, err := q.ListSetGroups(ctx)
	if err != nil {
		return c, fmt.Errorf("查詢套餐分組失敗：%w", err)
	}
	setChoices, err := q.ListSetChoices(ctx)
	if err != nil {
		return c, fmt.Errorf("查詢套餐的選擇失敗：%w", err)
	}
	availability, err := q.ListAvailability(ctx, locationID)
	if err != nil {
		return c, fmt.Errorf("查詢供應狀態失敗：%w", err)
	}
	for _, i := range items {
		c.items[i.ID] = i
	}
	for _, g := range groups {
		c.groups[g.MenuItemID] = append(c.groups[g.MenuItemID], g)
	}
	for _, o := range options {
		c.options[o.OptionGroupID] = append(c.options[o.OptionGroupID], o)
	}
	for _, g := range setGroups {
		c.setGroups[g.MenuItemID] = append(c.setGroups[g.MenuItemID], g)
	}
	for _, s := range setChoices {
		c.setChoices[s.SetGroupID] = append(c.setChoices[s.SetGroupID], s)
	}
	for _, a := range availability {
		c.unavailable[a.MenuItemID] = a.Availability != dbgen.ItemAvailabilityAvailable
	}
	return c, nil
}

// placement 是成立一張訂單需要的資料。visitID 與 customerName 剛好有一個。
type placement struct {
	brandID, locationID uuid.UUID
	visitID             *uuid.UUID
	customerName        *string
	placedBy            *string // 顧客自己點的是 nil
	requestID           uuid.UUID
	lines               []apigen.OrderLineInput
	expectedTotal       int
	past                *past // 離線收銀補傳時才有
}

// past 是已經在店裡發生過的訂單：編號由裝置產生，餐點也已經交給廚房。
type past struct {
	id uuid.UUID
	at time.Time
}

// place 成立訂單。同一個 requestID 重送時回傳原本那一張，不會重複點餐。
func place(ctx context.Context, tx pgx.Tx, p placement) (uuid.UUID, error) {
	q := dbgen.New(tx)
	// 之後的檢查與寫入都是排隊執行。鎖的順序：先門市，再來客。
	if err := q.LockLocation(ctx, p.locationID); err != nil {
		return uuid.Nil, fmt.Errorf("鎖定門市失敗：%w", err)
	}
	if p.visitID != nil {
		v, err := q.LockVisit(ctx, dbgen.LockVisitParams{ID: *p.visitID, LocationID: p.locationID})
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, apierr.NotFound("visit not found")
		}
		if err != nil {
			return uuid.Nil, fmt.Errorf("鎖定來客失敗：%w", err)
		}
		if v.LeftAt != nil {
			return uuid.Nil, apierr.Conflict("visit_ended", "the visit has ended")
		}
	}

	switch existing, err := q.FindOrderByRequest(ctx, p.requestID); {
	case err == nil && equal(existing.VisitID, p.visitID):
		return existing.ID, nil
	case err == nil:
		return uuid.Nil, apierr.Conflict("duplicate_request", "request ID was used for another order")
	case !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, fmt.Errorf("查詢訂單失敗：%w", err)
	}

	if p.visitID != nil {
		if err := PrepareChange(ctx, q, p.visitID, nil); err != nil {
			return uuid.Nil, err
		}
	}

	if p.visitID != nil && p.placedBy == nil {
		if err := RequireOnline(ctx, q, p.locationID); err != nil {
			return uuid.Nil, err
		}
		if err := RequireAccepting(ctx, q, p.locationID); err != nil {
			return uuid.Nil, err
		}
		// 已經鎖住來客，同時送出的也會一張一張計算。
		recent, err := q.CountGuestOrdersSince(ctx, dbgen.CountGuestOrdersSinceParams{VisitID: *p.visitID, Since: time.Now().Add(-guestOrderWindow)})
		if err != nil {
			return uuid.Nil, fmt.Errorf("計算訂單數量失敗：%w", err)
		}
		if recent >= guestOrderLimit {
			return uuid.Nil, &apierr.Error{
				Status: http.StatusTooManyRequests, Code: "too_many_orders", Message: "too many orders from this visit",
			}
		}
	}

	c, err := loadCatalog(ctx, q, p.locationID)
	if err != nil {
		return uuid.Nil, err
	}
	lines, err := c.price(p.lines, p.expectedTotal)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := create(ctx, tx, p, lines)
	if err != nil {
		return uuid.Nil, err
	}
	return id, PrintNew(ctx, tx, p.brandID, p.locationID, id)
}

// PrintNew 印一張新訂單的廚房單。
func PrintNew(ctx context.Context, tx pgx.Tx, brandID, locationID, orderID uuid.UUID) error {
	_, err := printKitchen(ctx, tx, kitchenTicket{brandID: brandID, locationID: locationID, orderID: orderID})
	return err
}

// create 取號並寫入訂單。要先鎖住門市。
func create(ctx context.Context, tx pgx.Tx, p placement, lines []line) (uuid.UUID, error) {
	q := dbgen.New(tx)
	// 確定要成立才取號：重送的訂單在前面就回傳了，不會用掉號碼。
	number, err := q.NextOrderNumber(ctx, p.locationID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("取得訂單號碼失敗：%w", err)
	}
	params := dbgen.CreateOrderParams{
		BrandID: p.brandID, LocationID: p.locationID, Number: number, VisitID: p.visitID,
		CustomerName: p.customerName, PlacedBy: p.placedBy, RequestID: p.requestID,
	}
	if p.past != nil {
		params.ID, params.CreatedAt = &p.past.id, &p.past.at
	}
	id, err := q.CreateOrder(ctx, params)
	if err != nil {
		return uuid.Nil, fmt.Errorf("建立訂單失敗：%w", err)
	}
	for _, l := range lines {
		item, err := createItem(ctx, q, p.brandID, id, nil, l, p.past != nil)
		if err != nil {
			return uuid.Nil, err
		}
		for _, part := range l.Parts {
			if _, err := createItem(ctx, q, p.brandID, id, &item, part, p.past != nil); err != nil {
				return uuid.Nil, err
			}
		}
	}
	return id, live.Publish(ctx, q, p.locationID)
}

// createItem 存下訂單品項。set 是所屬的套餐，served 是已經上完了。
func createItem(ctx context.Context, q *dbgen.Queries, brandID, orderID uuid.UUID, set *uuid.UUID, l line, served bool) (uuid.UUID, error) {
	options, err := json.Marshal(l.Options)
	if err != nil {
		return uuid.Nil, fmt.Errorf("轉換選項失敗：%w", err)
	}
	params := dbgen.CreateOrderItemParams{
		ID: l.id, BrandID: brandID, OrderID: orderID, MenuItemID: l.ItemID, Name: l.Name, Options: options,
		UnitPrice: int32(l.UnitPrice), Note: l.Note, Quantity: int32(l.Quantity), IsSet: len(l.Parts) > 0, SetItemID: set,
	}
	if served {
		params.ServedQuantity = params.Quantity
	}
	id, err := q.CreateOrderItem(ctx, params)
	if err != nil {
		return uuid.Nil, fmt.Errorf("建立訂單品項失敗：%w", err)
	}
	return id, nil
}

// RequireOnline 確認店裡看得到顧客送出的內容。
// 顧客用自己的行動網路，店裡斷網時仍然送得到這裡，但廚房與櫃台看不到。
func RequireOnline(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) error {
	offline, err := q.IsLocationOffline(ctx, locationID)
	if err != nil {
		return fmt.Errorf("查詢門市是否離線失敗：%w", err)
	}
	if offline {
		return apierr.Conflict("location_offline", "the location is offline")
	}
	return nil
}

func equal(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// OfVisit 列出來客的所有訂單。要在品牌的交易裡執行。
func OfVisit(ctx context.Context, tx pgx.Tx, visitID uuid.UUID) ([]apigen.Order, error) {
	rows, err := dbgen.New(tx).ListVisitOrders(ctx, visitID)
	if err != nil {
		return nil, fmt.Errorf("查詢訂單失敗：%w", err)
	}
	orders := make([]apigen.Order, 0, len(rows))
	for _, r := range rows {
		orders = append(orders, apigen.Order{
			Id: r.ID, Number: int(r.Number), VisitId: r.VisitID, CustomerName: r.CustomerName, PlacedBy: r.PlacedBy,
			CreatedAt: r.CreatedAt, Tables: []string{}, Paid: r.Paid,
		})
	}
	return orders, withItems(ctx, tx, orders)
}

// Takeout 查出一張外帶訂單。要在品牌的交易裡執行。
func Takeout(ctx context.Context, tx pgx.Tx, locationID, id uuid.UUID) (apigen.Order, error) {
	row, err := dbgen.New(tx).GetTakeoutOrder(ctx, dbgen.GetTakeoutOrderParams{ID: id, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return apigen.Order{}, apierr.NotFound("order not found")
	}
	if err != nil {
		return apigen.Order{}, fmt.Errorf("查詢訂單失敗：%w", err)
	}
	orders := []apigen.Order{{Id: row.ID, Number: int(row.Number)}}
	if err := withItems(ctx, tx, orders); err != nil {
		return apigen.Order{}, err
	}
	c := Charge(Subtotal(orders), Discount{Name: row.DiscountName, Percent: row.DiscountPercent, Amount: row.DiscountAmount}, 0)
	orders[0].Charges = &c
	return orders[0], nil
}

// Subtotal 是訂單中沒有取消的品項的總額。應付金額要再經過 Charge。
func Subtotal(orders []apigen.Order) int {
	total := 0
	for _, o := range orders {
		for _, i := range o.Items {
			total += i.UnitPrice * (i.Quantity - i.CancelledQuantity)
		}
	}
	return total
}

// withItems 一次查出所有訂單的品項再分配，不會每張訂單各查一次。套餐裡的每一道放在套餐的 Parts。
func withItems(ctx context.Context, tx pgx.Tx, orders []apigen.Order) error {
	ids := make([]uuid.UUID, 0, len(orders))
	index := map[uuid.UUID]int{}
	for i, o := range orders {
		ids = append(ids, o.Id)
		index[o.Id] = i
		orders[i].Items = []apigen.OrderItem{}
	}
	rows, err := dbgen.New(tx).ListOrderItems(ctx, ids)
	if err != nil {
		return fmt.Errorf("查詢訂單品項失敗：%w", err)
	}
	parts := map[uuid.UUID][]apigen.OrderItemPart{} // 以套餐的 ID 為鍵
	for _, r := range rows {
		if r.SetItemID != nil {
			part := apigen.OrderItemPart{
				Id: r.ID, Name: r.Name, Quantity: int(r.Quantity), ServedQuantity: int(r.ServedQuantity),
				CancelledQuantity: int(r.CancelledQuantity), Version: int(r.Version), StationId: r.StationID,
			}
			if err := json.Unmarshal(r.Options, &part.Options); err != nil {
				return fmt.Errorf("訂單品項 %s 的選項不正確：%w", r.ID, err)
			}
			parts[*r.SetItemID] = append(parts[*r.SetItemID], part)
			continue
		}
		item := apigen.OrderItem{
			Id: r.ID, Name: r.Name, UnitPrice: int(r.UnitPrice), Note: r.Note, Quantity: int(r.Quantity),
			ServedQuantity: int(r.ServedQuantity), CancelledQuantity: int(r.CancelledQuantity), Version: int(r.Version), StationId: r.StationID,
			Parts: []apigen.OrderItemPart{},
		}
		if err := json.Unmarshal(r.Options, &item.Options); err != nil {
			return fmt.Errorf("訂單品項 %s 的選項不正確：%w", r.ID, err)
		}
		o := &orders[index[r.OrderID]]
		o.Items = append(o.Items, item)
	}
	for _, o := range orders {
		for i := range o.Items {
			if p := parts[o.Items[i].Id]; p != nil {
				o.Items[i].Parts = p
			}
		}
	}
	return nil
}

// Open 列出還在用餐的來客點的，以及還沒結帳的外帶，給離線收銀機存起來。
// 一次查完所有桌，不會一桌查一次：離線收銀機每半分鐘就要一次。
func Open(ctx context.Context, tx pgx.Tx, locationID uuid.UUID) ([]apigen.Order, map[uuid.UUID]Discount, error) {
	rows, err := dbgen.New(tx).ListOpenOrders(ctx, locationID)
	if err != nil {
		return nil, nil, fmt.Errorf("查詢還沒結束的訂單失敗：%w", err)
	}
	orders, discounts := make([]apigen.Order, 0, len(rows)), map[uuid.UUID]Discount{}
	for _, r := range rows {
		orders = append(orders, apigen.Order{Id: r.ID, Number: int(r.Number), VisitId: r.VisitID, CustomerName: r.CustomerName, CreatedAt: r.CreatedAt})
		discounts[r.ID] = Discount{Name: r.DiscountName, Percent: r.DiscountPercent, Amount: r.DiscountAmount}
	}
	return orders, discounts, withItems(ctx, tx, orders)
}
