// Package device 處理門市裝置的綁定，以及在裝置上用員工編號與 PIN 切換操作的人（ADR-0005）。
package device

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
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/order"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/pin"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/token"
	"github.com/Alanwei0502/takotable/apps/api/internal/printer"
)

const (
	maxFailures = 5
	lockFor     = 15 * time.Minute
	// 一個班次的長度。過期後重新輸入 PIN 即可。
	sessionFor = 12 * time.Hour
)

// Handler 處理裝置相關的 API。
type Handler struct {
	db database.Beginner
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db} }

// ListDevices 列出門市綁定的裝置。
func (h *Handler) ListDevices(ctx context.Context, req apigen.ListDevicesRequestObject) (apigen.ListDevicesResponseObject, error) {
	res := apigen.ListDevices200JSONResponse{}
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		rows, err := dbgen.New(tx).ListDevices(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢裝置失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.Device{Id: r.ID, Name: r.Name, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, OfflineRegister: r.OfflineRegister, PracticedAt: r.PracticedAt})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// BindDevice 把一台裝置綁定到門市。憑證只在這時回傳一次。
func (h *Handler) BindDevice(ctx context.Context, req apigen.BindDeviceRequestObject) (apigen.BindDeviceResponseObject, error) {
	var tok string
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		var hash []byte
		tok, hash = token.New(m.BrandID)
		if err := dbgen.New(tx).CreateDevice(ctx, dbgen.CreateDeviceParams{
			BrandID: m.BrandID, LocationID: l.ID, Name: req.Body.Name, TokenHash: hash,
		}); err != nil {
			return fmt.Errorf("綁定裝置失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.DeviceBound, audit.Detail{"device": req.Body.Name, "location": l.Name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.BindDevice201JSONResponse{Token: tok}, nil
}

// RevokeDevice 撤銷裝置，正在上面操作的人也會立刻失效。
func (h *Handler) RevokeDevice(ctx context.Context, req apigen.RevokeDeviceRequestObject) (apigen.RevokeDeviceResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, m access.Member, l dbgen.Location) error {
		name, err := dbgen.New(tx).RevokeDevice(ctx, dbgen.RevokeDeviceParams{ID: req.Device, LocationID: l.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("device not found")
		}
		if err != nil {
			return fmt.Errorf("撤銷裝置失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.DeviceRevoked, audit.Detail{"device": name, "location": l.Name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RevokeDevice204Response{}, nil
}

// GetDevice 回傳這台裝置綁定的門市。
func (h *Handler) GetDevice(ctx context.Context, _ apigen.GetDeviceRequestObject) (apigen.GetDeviceResponseObject, error) {
	var res apigen.GetDevice200JSONResponse
	err := h.inDevice(ctx, func(tx pgx.Tx, d dbgen.GetDeviceRow) error {
		pause, err := order.PauseOf(ctx, dbgen.New(tx), d.LocationID)
		if err != nil {
			return err
		}
		printers, err := printer.Alerts(ctx, dbgen.New(tx), d.LocationID)
		if err != nil {
			return err
		}
		counter, err := printer.CounterOf(ctx, dbgen.New(tx), d.LocationID)
		if err != nil {
			return err
		}
		qr, err := printer.QRPrinterOf(ctx, dbgen.New(tx), d.LocationID)
		if err != nil {
			return err
		}
		screens, err := kitchenScreens(ctx, dbgen.New(tx), d.LocationID)
		if err != nil {
			return err
		}
		unconfirmed, err := dbgen.New(tx).CountUnconfirmed(ctx, d.LocationID)
		if err != nil {
			return fmt.Errorf("查詢待確認的離線紀錄失敗：%w", err)
		}
		res = apigen.GetDevice200JSONResponse{
			ReceiptPrinting: counter != nil,
			QrPrinting:      qr != nil,
			PickupBoard:     d.PickupBoardEnabled,
			OfflineRegister: d.OfflineRegister,
			Unconfirmed:     int(unconfirmed),
			OrderingPause:   pause,
			Printers:        printers,
			KitchenScreens:  screens,
			Name:            d.Name,
			Brand:           apigen.Location{Slug: d.BrandSlug, Name: d.BrandName},
			Location:        apigen.Location{Slug: d.LocationSlug, Name: d.LocationName},
			Suspended:       d.Suspended,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// kitchenScreens 列出門市用來看「廚房」的裝置，以及是不是沒有開著。
func kitchenScreens(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) ([]apigen.KitchenScreen, error) {
	rows, err := q.ListKitchenScreens(ctx, locationID)
	if err != nil {
		return nil, fmt.Errorf("查詢廚房的畫面失敗：%w", err)
	}
	screens := []apigen.KitchenScreen{}
	for _, r := range rows {
		screens = append(screens, apigen.KitchenScreen{DeviceId: r.ID, Name: r.Name, Missing: r.Missing})
	}
	return screens, nil
}

// ReportPresence 記錄裝置的畫面是不是開著、在看哪一頁。
// 用來判斷店裡有沒有斷網（order 的 location_offline），以及廚房的畫面是不是沒有開著。
func (h *Handler) ReportPresence(ctx context.Context, req apigen.ReportPresenceRequestObject) (apigen.ReportPresenceResponseObject, error) {
	err := h.inDevice(ctx, func(tx pgx.Tx, d dbgen.GetDeviceRow) error {
		q := dbgen.New(tx)
		if err := q.ReportPresence(ctx, dbgen.ReportPresenceParams{
			ID: d.ID, Watching: req.Body.Watching, Screen: (*string)(req.Body.Screen),
		}); err != nil {
			return fmt.Errorf("記錄裝置的回報失敗：%w", err)
		}
		// 其他裝置可能正在提醒，恢復時讓提醒消失。平常的回報不通知，否則每 20 秒每一台都會重新讀取。
		if d.KitchenMissing && req.Body.Screen != nil {
			return live.Publish(ctx, q, d.LocationID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.ReportPresence204Response{}, nil
}

// DismissKitchenScreen 不再提醒這台裝置的廚房畫面沒有開著，直到它又打開「廚房」。
func (h *Handler) DismissKitchenScreen(ctx context.Context, req apigen.DismissKitchenScreenRequestObject) (apigen.DismissKitchenScreenResponseObject, error) {
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(tx pgx.Tx, _ access.Member, l dbgen.Location) error {
		q := dbgen.New(tx)
		n, err := q.DismissKitchenScreen(ctx, dbgen.DismissKitchenScreenParams{ID: req.Device, LocationID: l.ID})
		if err != nil {
			return fmt.Errorf("取消提醒廚房的畫面失敗：%w", err)
		}
		if n == 0 {
			return apierr.NotFound("device not found")
		}
		return live.Publish(ctx, q, l.ID)
	})
	if err != nil {
		return nil, err
	}
	return apigen.DismissKitchenScreen204Response{}, nil
}

// StartOperator 用員工編號與 PIN 換一張操作憑證，取代裝置上前一位操作的人。
func (h *Handler) StartOperator(ctx context.Context, req apigen.StartOperatorRequestObject) (apigen.StartOperatorResponseObject, error) {
	var tok string
	// PIN 錯誤時交易仍然要 commit，失敗次數才會留下來。所以結果放在 denied，不從 fn 回傳。
	var denied error
	err := h.inDevice(ctx, func(tx pgx.Tx, d dbgen.GetDeviceRow) error {
		var member dbgen.LockMemberForPINRow
		var err error
		member, denied, err = CheckPIN(ctx, tx, d.LocationID, req.Body.EmployeeNumber, req.Body.Pin)
		if err != nil || denied != nil {
			return err
		}
		var hash []byte
		tok, hash = token.New(d.BrandID)
		expires := time.Now().Add(sessionFor)
		if err := dbgen.New(tx).SetOperator(ctx, dbgen.SetOperatorParams{
			ID: d.ID, OperatorID: &member.ID, OperatorTokenHash: hash, OperatorExpiresAt: &expires,
		}); err != nil {
			return fmt.Errorf("切換操作者失敗：%w", err)
		}
		return nil
	})
	if err := errors.Join(err, denied); err != nil {
		return nil, err
	}
	return apigen.StartOperator201JSONResponse{Token: tok}, nil
}

// CheckPIN 檢查員工編號與 PIN。denied 是要告訴使用者的原因，這時交易仍然要 commit，才能記下失敗次數。
func CheckPIN(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, number, code string) (m dbgen.LockMemberForPINRow, denied, err error) {
	// 不分辨編號不存在、PIN 錯誤、鎖定中或沒有這家門市的權限，才不能用來試出有哪些編號。
	wrong := apierr.Invalid("pin_incorrect", "employee number or PIN is incorrect")
	q := dbgen.New(tx)
	m, err = q.LockMemberForPIN(ctx, dbgen.LockMemberForPINParams{EmployeeNumber: &number, LocationID: locationID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return m, nil, fmt.Errorf("查詢員工編號失敗：%w", err)
	}
	if err != nil || !m.Allowed || m.PinHash == nil || m.Locked {
		pin.Hash(code) // 花一樣的計算時間，否則從回應快慢就看得出編號存不存在
		return m, wrong, nil
	}
	ok, err := pin.Verify(*m.PinHash, code)
	if err != nil {
		return m, nil, err
	}
	if !ok {
		err := q.RecordPINFailure(ctx, dbgen.RecordPINFailureParams{
			ID: m.ID, MaxFailures: maxFailures, LockedUntil: time.Now().Add(lockFor),
		})
		if err != nil {
			return m, nil, fmt.Errorf("記錄 PIN 錯誤失敗：%w", err)
		}
		return m, wrong, nil
	}
	if err := q.ResetPINFailures(ctx, m.ID); err != nil {
		return m, nil, fmt.Errorf("重設 PIN 錯誤次數失敗：%w", err)
	}
	return m, nil, nil
}

// Approve 是主管授權：由在場的店長以上輸入自己的員工編號與 PIN 核准，回傳核准者的名稱。
// 目前操作的人本身是店長也要重新輸入，避免別人趁裝置沒人看著時操作。
// denied 的意義和 CheckPIN 相同：不能再做其他變更，但交易要 commit。
func Approve(ctx context.Context, tx pgx.Tx, locationID uuid.UUID, by apigen.PinCredential) (approver string, denied, err error) {
	m, denied, err := CheckPIN(ctx, tx, locationID, by.EmployeeNumber, by.Pin)
	if err != nil || denied != nil {
		return "", denied, err
	}
	if m.Role == dbgen.MemberRoleStaff {
		return "", apierr.Invalid("approver_not_manager", "approval requires a manager"), nil
	}
	return m.DisplayName, nil, nil
}

// GetOperator 回傳目前操作的人。
func (h *Handler) GetOperator(ctx context.Context, _ apigen.GetOperatorRequestObject) (apigen.GetOperatorResponseObject, error) {
	m, err := h.operator(ctx)
	if err != nil {
		return nil, err
	}
	return apigen.GetOperator200JSONResponse{DisplayName: m.DisplayName, Role: apigen.Role(m.Role)}, nil
}

// EndOperator 結束操作，讓下一位輸入 PIN。
func (h *Handler) EndOperator(ctx context.Context, _ apigen.EndOperatorRequestObject) (apigen.EndOperatorResponseObject, error) {
	m, err := h.operator(ctx)
	if err != nil {
		return nil, err
	}
	err = database.InBrand(ctx, h.db, m.BrandID, func(tx pgx.Tx) error { return dbgen.New(tx).ClearOperator(ctx, m.DeviceID) })
	if err != nil {
		return nil, fmt.Errorf("結束操作失敗：%w", err)
	}
	return apigen.EndOperator204Response{}, nil
}

func (h *Handler) operator(ctx context.Context) (access.Member, error) {
	raw, _ := auth.OperatorToken(ctx)
	return access.Operator(ctx, h.db, raw)
}

func (h *Handler) inDevice(ctx context.Context, fn func(tx pgx.Tx, d dbgen.GetDeviceRow) error) error {
	return InDevice(ctx, h.db, fn)
}

// InDevice 由裝置憑證找出裝置，再於該品牌的交易裡執行 fn。
func InDevice(ctx context.Context, db database.Beginner, fn func(tx pgx.Tx, d dbgen.GetDeviceRow) error) error {
	unbound := apierr.Unauthorized("device is not bound")
	raw, _ := auth.DeviceToken(ctx)
	brandID, hash, err := token.Parse(raw)
	if err != nil {
		return unbound
	}
	return database.InBrand(ctx, db, brandID, func(tx pgx.Tx) error {
		d, err := dbgen.New(tx).GetDevice(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return unbound
		}
		if err != nil {
			return fmt.Errorf("查詢裝置失敗：%w", err)
		}
		return fn(tx, d)
	})
}
