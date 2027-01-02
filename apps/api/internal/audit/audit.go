// Package audit 記錄與查詢敏感操作：誰、什麼時候、做了什麼。
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// Action 是操作的種類，前端用它對應到各語系的說明（訊息檔的 Activity.action）。
type Action string

// 目前會記錄的操作。
const (
	MemberInvited          Action = "member_invited"
	InvitationRevoked      Action = "invitation_revoked"
	MemberJoined           Action = "member_joined"
	MemberRoleChanged      Action = "member_role_changed"
	MemberLocationsChanged Action = "member_locations_changed"
	MemberRemoved          Action = "member_removed"
	StaffAdded             Action = "staff_added"
	StaffPINReset          Action = "staff_pin_reset"
	DeviceBound            Action = "device_bound"
	DeviceRevoked          Action = "device_revoked"
	OfflineRegisterSet     Action = "offline_register_set"
	OfflineRegisterUnset   Action = "offline_register_unset"
	OfflineRecordResolved  Action = "offline_record_resolved"
	OrderItemCancelled     Action = "order_item_cancelled"
	BillVoided             Action = "bill_voided"
	BillBackdated          Action = "bill_backdated"
	VisitLeftUnpaid        Action = "visit_left_unpaid"
	LinePaySet             Action = "line_pay_set"
	LinePayRemoved         Action = "line_pay_removed"
	ServiceChargeSet       Action = "service_charge_set"
	StaffCallsSet          Action = "staff_calls_set"
	GuestWaitlistSet       Action = "guest_waitlist_set"
	PickupBoardSet         Action = "pickup_board_set"
	TakeoutSet             Action = "takeout_set"
	TakeoutCancelled       Action = "takeout_cancelled"
	CashFloatSet           Action = "cash_float_set"
	CashCounted            Action = "cash_counted"
	DiscountAdded          Action = "discount_added"
	DiscountRemoved        Action = "discount_removed"
	DiscountApplied        Action = "discount_applied"
	DiscountCancelled      Action = "discount_cancelled"
	PaymentMethodAdded     Action = "payment_method_added"
	PaymentMethodRemoved   Action = "payment_method_removed"
	PrinterAdded           Action = "printer_added"
	PrinterRemoved         Action = "printer_removed"
	DrawerOpened           Action = "drawer_opened"
	MenuItemAdded          Action = "menu_item_added"
	MenuItemRemoved        Action = "menu_item_removed"
	MenuItemRenamed        Action = "menu_item_renamed"
	MenuItemPriceChanged   Action = "menu_item_price_changed"
	MenuOptionPriceChanged Action = "menu_option_price_changed" // 選項的加價，以及套餐裡的加價
	GuestDataErased        Action = "guest_data_erased"         // 只寫筆數，不寫是誰的資料
	BrandExported          Action = "brand_exported"
)

// Detail 是說明文字需要的內容。值都存成當時的文字，之後改名或刪除也看得懂。
type Detail map[string]string

// Record 寫入一筆紀錄。要和操作本身用同一個交易：操作失敗就不會留下紀錄，
// 紀錄寫不進去時操作也不會生效。
func Record(ctx context.Context, tx pgx.Tx, actor access.Member, action Action, detail Detail) error {
	raw, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("轉換稽核紀錄失敗：%w", err)
	}
	err = dbgen.New(tx).CreateAuditLog(ctx, dbgen.CreateAuditLogParams{
		BrandID: actor.BrandID, ActorMemberID: &actor.ID, ActorName: actor.DisplayName,
		Action: string(action), Detail: raw,
	})
	if err != nil {
		return fmt.Errorf("寫入稽核紀錄失敗：%w", err)
	}
	return nil
}

// maxRows 是一次最多回傳的筆數。
const maxRows = 200

// Handler 處理稽核紀錄的查詢。
type Handler struct {
	db database.Beginner
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db} }

// ListAuditLogs 列出最近的稽核紀錄，新的在前。
func (h *Handler) ListAuditLogs(ctx context.Context, req apigen.ListAuditLogsRequestObject) (apigen.ListAuditLogsResponseObject, error) {
	res := apigen.ListAuditLogs200JSONResponse{}
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, m access.Member) error {
		if err := m.RequireAdmin(); err != nil {
			return err
		}
		rows, err := dbgen.New(tx).ListAuditLogs(ctx, maxRows)
		if err != nil {
			return fmt.Errorf("查詢稽核紀錄失敗：%w", err)
		}
		for _, r := range rows {
			entry := apigen.AuditLog{Id: r.ID, At: r.CreatedAt, Actor: r.ActorName, Action: r.Action}
			if err := json.Unmarshal(r.Detail, &entry.Detail); err != nil {
				return fmt.Errorf("稽核紀錄 %s 的內容不正確：%w", r.ID, err)
			}
			res = append(res, entry)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
