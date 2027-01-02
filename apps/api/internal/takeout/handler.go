// Package takeout 處理顧客在網站上點的外帶。店員在櫃台點的外帶是一般的訂單（internal/order）。
package takeout

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/order"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// Handler 處理線上外帶的 API。
type Handler struct {
	db  database.Beginner
	now func() time.Time
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db, now: time.Now} }

// GetTakeoutSetting 查看線上外帶的設定。
func (h *Handler) GetTakeoutSetting(ctx context.Context, req apigen.GetTakeoutSettingRequestObject) (apigen.GetTakeoutSettingResponseObject, error) {
	var res apigen.GetTakeoutSetting200JSONResponse
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(_ pgx.Tx, _ access.Member, l dbgen.Location) error {
		res = apigen.GetTakeoutSetting200JSONResponse{
			Enabled: l.TakeoutEnabled, LeadMinutes: int(l.TakeoutLeadMinutes), PerTime: int(l.TakeoutPerTime),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetTakeoutSetting 設定線上外帶。顧客一律先付款，所以沒有設定 LINE Pay 的門市不能開放。
func (h *Handler) SetTakeoutSetting(ctx context.Context, req apigen.SetTakeoutSettingRequestObject) (apigen.SetTakeoutSettingResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		if req.Body.Enabled {
			ready, err := hasLinePay(ctx, q, l)
			if err != nil {
				return err
			}
			if !ready {
				return apierr.Conflict("line_pay_required", "set up LINE Pay before accepting online takeout")
			}
		}
		if err := q.SetTakeoutSetting(ctx, dbgen.SetTakeoutSettingParams{
			ID: l.ID, Enabled: req.Body.Enabled, LeadMinutes: int32(req.Body.LeadMinutes), PerTime: int32(req.Body.PerTime),
		}); err != nil {
			return fmt.Errorf("儲存線上外帶的設定失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.TakeoutSet, audit.Detail{
			"location": l.Name, "enabled": strconv.FormatBool(req.Body.Enabled),
			"lead": strconv.Itoa(req.Body.LeadMinutes), "perTime": strconv.Itoa(req.Body.PerTime),
		})
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetTakeoutSetting204Response{}, nil
}

// GetTakeoutTimes 列出顧客今天可以選的取餐時間。
func (h *Handler) GetTakeoutTimes(ctx context.Context, req apigen.GetTakeoutTimesRequestObject) (apigen.GetTakeoutTimesResponseObject, error) {
	var res apigen.GetTakeoutTimes200JSONResponse
	err := access.InShop(ctx, h.db, req.Brand, func(tx pgx.Tx, brand dbgen.PublicBrand) error {
		l, err := access.ShopLocation(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		q := dbgen.New(tx)
		open, err := isOpen(ctx, q, l)
		if err != nil {
			return err
		}
		if !open {
			return apierr.NotFound("online takeout is not available at this location")
		}
		r, err := loadRules(ctx, q, l)
		if err != nil {
			return err
		}
		res = apigen.GetTakeoutTimes200JSONResponse{
			BrandName: brand.Name, LocationName: l.Name, TimeZone: l.Timezone, Times: []apigen.PickupTime{},
		}
		if res.OrderingPause, err = order.PauseOf(ctx, q, l.ID); err != nil {
			return err
		}
		now := h.now()
		taken, err := countTakeouts(ctx, q, l.ID, uuid.Nil, now)
		if err != nil {
			return err
		}
		for _, at := range r.times(now) {
			res.Times = append(res.Times, apigen.PickupTime{At: at, Available: taken[at.Unix()] < int64(l.TakeoutPerTime)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// isOpen 是門市有沒有接受線上外帶。開放之後才移除 LINE Pay 的，也當作沒有開放。
func isOpen(ctx context.Context, q *dbgen.Queries, l dbgen.Location) (bool, error) {
	if !l.TakeoutEnabled {
		return false, nil
	}
	return hasLinePay(ctx, q, l)
}

func hasLinePay(ctx context.Context, q *dbgen.Queries, l dbgen.Location) (bool, error) {
	_, err := q.GetLinePayAccount(ctx, l.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("查詢 LINE Pay 設定失敗：%w", err)
	}
	return true, nil
}

func loadRules(ctx context.Context, q *dbgen.Queries, l dbgen.Location) (rules, error) {
	zone, err := time.LoadLocation(l.Timezone)
	if err != nil {
		return rules{}, fmt.Errorf("門市的時區不正確：%w", err)
	}
	rows, err := q.ListOpeningHours(ctx, l.ID)
	if err != nil {
		return rules{}, fmt.Errorf("查詢營業時間失敗：%w", err)
	}
	r := rules{zone: zone, lead: time.Duration(l.TakeoutLeadMinutes) * time.Minute}
	for _, x := range rows {
		opens, err := time.Parse("15:04", x.OpensAt)
		if err != nil {
			return rules{}, fmt.Errorf("營業時間格式不正確：%w", err)
		}
		closes, err := time.Parse("15:04", x.ClosesAt)
		if err != nil {
			return rules{}, fmt.Errorf("營業時間格式不正確：%w", err)
		}
		r.hours = append(r.hours, openHours{
			weekday: time.Weekday(x.Weekday), opens: opens.Hour()*60 + opens.Minute(), closes: closes.Hour()*60 + closes.Minute(),
		})
	}
	return r, nil
}
