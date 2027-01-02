// Package offline 處理離線收銀：斷網時由指定的一台門市裝置點餐與收現金，恢復後補傳（ADR-0009）。
package offline

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/device"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/visit"
)

// Handler 處理離線收銀的 API。
type Handler struct {
	db     database.Beginner
	images menu.Images
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, images menu.Images) *Handler {
	return &Handler{db: db, images: images}
}

// SetOfflineRegister 指定斷網時用來收銀的裝置，取代原本的那一台。
func (h *Handler) SetOfflineRegister(ctx context.Context, req apigen.SetOfflineRegisterRequestObject) (apigen.SetOfflineRegisterResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		// 兩個人同時指定不同的裝置時要排隊，後面的取代前面的。
		if err := q.LockLocation(ctx, l.ID); err != nil {
			return fmt.Errorf("鎖定門市失敗：%w", err)
		}
		before, err := q.ClearOfflineRegister(ctx, l.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("取消離線收銀機失敗：%w", err)
		}
		had, next := err == nil, req.Body.DeviceId
		if next == nil {
			if !had {
				return nil
			}
			if err := audit.Record(ctx, tx, m, audit.OfflineRegisterUnset, audit.Detail{"location": l.Name}); err != nil {
				return err
			}
			return live.Publish(ctx, q, l.ID)
		}
		name, err := q.SetOfflineRegister(ctx, dbgen.SetOfflineRegisterParams{ID: *next, LocationID: l.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("device not found")
		}
		if err != nil {
			return fmt.Errorf("指定離線收銀機失敗：%w", err)
		}
		if had && before == *next {
			return nil
		}
		if err := audit.Record(ctx, tx, m, audit.OfflineRegisterSet, audit.Detail{"location": l.Name, "device": name}); err != nil {
			return err
		}
		// 裝置收到通知後會重新讀取，新的那一台馬上開始準備，舊的那一台把資料刪掉。
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetOfflineRegister204Response{}, nil
}

// GetOfflineData 回傳斷網時需要的資料。
func (h *Handler) GetOfflineData(ctx context.Context, _ apigen.GetOfflineDataRequestObject) (apigen.GetOfflineDataResponseObject, error) {
	var res apigen.GetOfflineData200JSONResponse
	err := device.InDevice(ctx, h.db, func(tx pgx.Tx, d dbgen.GetDeviceRow) error {
		if !d.OfflineRegister {
			return apierr.Conflict("not_offline_register", "this device is not the offline register")
		}
		q, now := dbgen.New(tx), time.Now()
		l, err := q.GetLocation(ctx, d.LocationID)
		if err != nil {
			return fmt.Errorf("查詢門市失敗：%w", err)
		}
		m, err := menu.OfLocation(ctx, tx, h.images, l.ID)
		if err != nil {
			return err
		}
		withoutImages(m.Categories)
		tables, err := visit.FloorTables(ctx, q, l, now)
		if err != nil {
			return err
		}
		operators, err := q.ListOperatorNames(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢操作的人失敗：%w", err)
		}
		res = apigen.GetOfflineData200JSONResponse{
			TakenAt: now, TimeZone: l.Timezone, ServiceChargePercent: int(l.ServiceChargePercent), Operators: operators, Tables: tables,
			Menu:   apigen.ShopMenu{BrandName: d.BrandName, LocationName: l.Name, Categories: m.Categories, SoldOutItemIds: m.SoldOutItemIDs},
			Visits: []apigen.OfflineVisit{}, Takeouts: []apigen.OfflineTakeout{},
		}
		return addOpen(ctx, tx, l.ID, (*apigen.OfflineData)(&res))
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// withoutImages 拿掉照片的網址：斷網時載入不了。
func withoutImages(categories []apigen.MenuCategory) {
	for _, c := range categories {
		for i := range c.Items {
			c.Items[i].ImageKey, c.Items[i].ImageUrl = nil, nil
		}
	}
}

// addOpen 加上還在用餐的來客與還沒結帳的外帶。
func addOpen(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, data *apigen.OfflineData) error {
	visits, err := dbgen.New(tx).ListOpenVisits(ctx, locationID)
	if err != nil {
		return fmt.Errorf("查詢來客失敗：%w", err)
	}
	orders, discounts, err := order.Open(ctx, tx, locationID)
	if err != nil {
		return err
	}
	items := map[uuid.UUID][]apigen.OrderItem{}
	for _, o := range orders {
		if o.VisitId != nil {
			items[*o.VisitId] = append(items[*o.VisitId], o.Items...)
			continue
		}
		if order.Subtotal([]apigen.Order{o}) == 0 { // 全部取消了，沒有錢要收
			continue
		}
		data.Takeouts = append(data.Takeouts, apigen.OfflineTakeout{
			Id: o.Id, Number: o.Number, CustomerName: *o.CustomerName, CreatedAt: o.CreatedAt, Discount: discountOf(discounts[o.Id]), Items: o.Items,
		})
	}
	for _, v := range visits {
		data.Visits = append(data.Visits, apigen.OfflineVisit{
			Id: v.ID, PartySize: int(v.PartySize), SeatedAt: v.SeatedAt, ServiceChargePercent: int(v.ServiceChargePercent),
			Discount: discountOf(order.Discount{Name: v.DiscountName, Percent: v.DiscountPercent, Amount: v.DiscountAmount}),
			Paid:     v.Paid, Split: v.Split, Items: append([]apigen.OrderItem{}, items[v.ID]...),
		})
	}
	return nil
}

func discountOf(d order.Discount) *apigen.OfflineDiscount {
	if d.Name == nil {
		return nil
	}
	return &apigen.OfflineDiscount{Name: *d.Name, Percent: toInt(d.Percent), Amount: toInt(d.Amount)}
}

func toInt(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}
