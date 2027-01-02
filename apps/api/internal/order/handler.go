package order

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/printer"
)

// Handler 處理訂單的 API。
type Handler struct {
	db database.Beginner
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db} }

// PlaceGuestOrder 是顧客掃 QR code 點餐。
func (h *Handler) PlaceGuestOrder(ctx context.Context, req apigen.PlaceGuestOrderRequestObject) (apigen.PlaceGuestOrderResponseObject, error) {
	var id uuid.UUID
	b := req.Body
	err := access.InVisit(ctx, h.db, b.Token, func(tx pgx.Tx, brandID uuid.UUID, v dbgen.GetVisitByTokenRow) (err error) {
		id, err = place(ctx, tx, placement{
			brandID: brandID, locationID: v.LocationID, visitID: &v.ID,
			requestID: b.RequestId, lines: b.Items, expectedTotal: b.ExpectedTotal,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.PlaceGuestOrder201JSONResponse{Id: id}, nil
}

// PlaceVisitOrder 是成員替來客點餐。
func (h *Handler) PlaceVisitOrder(ctx context.Context, req apigen.PlaceVisitOrderRequestObject) (apigen.PlaceVisitOrderResponseObject, error) {
	var id uuid.UUID
	b := req.Body
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) (err error) {
		id, err = place(ctx, tx, placement{
			brandID: m.BrandID, locationID: l.ID, visitID: &req.Visit, placedBy: &m.DisplayName,
			requestID: b.RequestId, lines: b.Items, expectedTotal: b.ExpectedTotal,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.PlaceVisitOrder201JSONResponse{Id: id}, nil
}

// PlaceTakeoutOrder 是成員建立外帶訂單。
func (h *Handler) PlaceTakeoutOrder(ctx context.Context, req apigen.PlaceTakeoutOrderRequestObject) (apigen.PlaceTakeoutOrderResponseObject, error) {
	var id uuid.UUID
	b := req.Body
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) (err error) {
		id, err = place(ctx, tx, placement{
			brandID: m.BrandID, locationID: l.ID, customerName: &b.CustomerName, placedBy: &m.DisplayName,
			requestID: b.RequestId, lines: b.Items, expectedTotal: b.ExpectedTotal,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.PlaceTakeoutOrder201JSONResponse{Id: id}, nil
}

// ListOrders 列出還沒上完的訂單。
func (h *Handler) ListOrders(ctx context.Context, req apigen.ListOrdersRequestObject) (apigen.ListOrdersResponseObject, error) {
	res := apigen.ListOrders200JSONResponse{Orders: []apigen.Order{}}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListPendingOrders(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢訂單失敗：%w", err)
		}
		res.TimeZone = l.Timezone
		stations, err := printer.Stations(ctx, dbgen.New(tx))
		if err != nil {
			return err
		}
		printing, err := dbgen.New(tx).ListStationPrinters(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢廚房單的設定失敗：%w", err)
		}
		res.Stations, res.KitchenPrinting = stations, len(printing) > 0
		for _, r := range rows {
			res.Orders = append(res.Orders, apigen.Order{
				Id: r.ID, Number: int(r.Number), VisitId: r.VisitID, CustomerName: r.CustomerName, PlacedBy: r.PlacedBy,
				CreatedAt: r.CreatedAt, Tables: r.TableNames, Paid: r.Paid, AwaitingPickup: r.AwaitingPickup,
			})
			if r.PickupAt != nil && r.StartAt != nil && r.Phone != nil {
				res.Orders[len(res.Orders)-1].Online = &apigen.OnlineOrder{PickupAt: *r.PickupAt, StartAt: *r.StartAt, Phone: *r.Phone}
			}
		}
		if err := withItems(ctx, tx, res.Orders); err != nil {
			return err
		}
		for i, r := range rows {
			if r.VisitID == nil { // 內用的金額要看整組來客，不是一張訂單
				c := Charge(Subtotal(res.Orders[i:i+1]), Discount{Name: r.DiscountName, Percent: r.DiscountPercent, Amount: r.DiscountAmount}, 0)
				res.Orders[i].Charges = &c
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetItemServed 設定品項已經上了幾份。用總數而不是增加的數量，按錯時可以改回來。
func (h *Handler) SetItemServed(ctx context.Context, req apigen.SetItemServedRequestObject) (apigen.SetItemServedResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		item, err := getItem(ctx, q, l.ID, req.Item, req.Body.Version)
		if err != nil {
			return err
		}
		if item.IsSet {
			return apierr.Invalid("set_served_by_part", "serve the items in a set meal one by one")
		}
		if item.SetItemID != nil {
			// 同一份套餐的兩道可能同時在不同的出餐區上菜。先鎖住套餐，後面那一個才算得到前面的。
			if err := q.LockOrderItem(ctx, *item.SetItemID); err != nil {
				return fmt.Errorf("鎖定套餐失敗：%w", err)
			}
		}
		if req.Body.ServedQuantity > int(item.Quantity-item.CancelledQuantity) {
			return apierr.Invalid("quantity_exceeded", "quantity exceeds what was ordered")
		}
		n, err := q.SetItemServed(ctx, dbgen.SetItemServedParams{
			ID: item.ID, Version: item.Version, ServedQuantity: int32(req.Body.ServedQuantity),
		})
		if err := changed(n, err); err != nil {
			return err
		}
		if item.SetItemID != nil {
			if err := q.SyncSetServed(ctx, *item.SetItemID); err != nil {
				return fmt.Errorf("更新套餐的進度失敗：%w", err)
			}
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetItemServed204Response{}, nil
}

// CancelItem 取消還沒上菜的份數。套餐整份一起取消，已經上了其中一道的那一份不能取消。
func (h *Handler) CancelItem(ctx context.Context, req apigen.CancelItemRequestObject) (apigen.CancelItemResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 和結帳用同一個鎖：不能在收錢的同時把品項取消掉。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		item, err := getItem(ctx, q, l.ID, req.Item, req.Body.Version)
		if err != nil {
			return err
		}
		if item.Online { // 顧客已經付清了，只退其中一道的錢做不到
			return apierr.Invalid("takeout_cancelled_whole", "cancel the whole online takeout instead of one of its items")
		}
		if err := PrepareChange(ctx, q, item.VisitID, &item.OrderID); err != nil {
			return err
		}
		if item.SetItemID != nil {
			return apierr.Invalid("set_cancelled_whole", "cancel the whole set meal instead of one of its items")
		}
		if req.Body.Quantity > int(item.Quantity-item.CancelledQuantity-item.StartedQuantity) {
			return apierr.Invalid("quantity_exceeded", "only items that are not served can be cancelled")
		}
		n, err := q.CancelItem(ctx, dbgen.CancelItemParams{ID: item.ID, Version: item.Version, Quantity: int32(req.Body.Quantity)})
		if err := changed(n, err); err != nil {
			return err
		}
		if item.IsSet {
			if err := q.CancelSetParts(ctx, dbgen.CancelSetPartsParams{SetItemID: item.ID, Quantity: int32(req.Body.Quantity)}); err != nil {
				return fmt.Errorf("取消套餐裡的餐點失敗：%w", err)
			}
		}
		if err := q.EndPickupIfCancelled(ctx, item.OrderID); err != nil {
			return fmt.Errorf("更新取餐的狀態失敗：%w", err)
		}
		if _, err := printKitchen(ctx, tx, kitchenTicket{
			brandID: m.BrandID, locationID: l.ID, orderID: item.OrderID, heading: "取消", item: item.ID, quantity: req.Body.Quantity,
		}); err != nil {
			return err
		}
		if err := live.Publish(ctx, q, l.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, m, audit.OrderItemCancelled, audit.Detail{
			"item": item.Name, "quantity": strconv.Itoa(req.Body.Quantity), "order": strconv.Itoa(int(item.Number)), "location": l.Name,
		})
	})
	if err != nil {
		return nil, err
	}
	return apigen.CancelItem204Response{}, nil
}

var errOrderChanged = apierr.Conflict("order_changed", "the order was changed by someone else")

// getItem 讀取品項並核對版本。之後的 UPDATE 會再比對一次版本：
// 讀取之後、更新之前別人仍然可能先改掉。
func getItem(ctx context.Context, q *dbgen.Queries, locationID, id uuid.UUID, version int) (dbgen.GetOrderItemRow, error) {
	item, err := q.GetOrderItem(ctx, dbgen.GetOrderItemParams{ID: id, LocationID: locationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return item, apierr.NotFound("order item not found")
	}
	if err != nil {
		return item, fmt.Errorf("查詢訂單品項失敗：%w", err)
	}
	if int(item.Version) != version {
		return item, errOrderChanged
	}
	return item, nil
}

func changed(n int64, err error) error {
	if err != nil {
		return fmt.Errorf("更新訂單品項失敗：%w", err)
	}
	if n == 0 {
		return errOrderChanged
	}
	return nil
}
