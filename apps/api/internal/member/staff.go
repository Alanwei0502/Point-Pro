package member

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/pin"
)

// 店員沒有登入帳號，由店長以上直接建立，只在門市裝置上用員工編號與 PIN 操作。

func (h *Handler) inLocation(ctx context.Context, brand, location string, fn func(tx pgx.Tx, q *dbgen.Queries, m access.Member, l dbgen.Location) error) error {
	return access.InBrand(ctx, h.db, brand, func(tx pgx.Tx, m access.Member) error {
		l, err := m.Location(ctx, tx, location)
		if err != nil {
			return err
		}
		return fn(tx, dbgen.New(tx), m, l)
	})
}

// ListStaff 列出門市的店員。
func (h *Handler) ListStaff(ctx context.Context, req apigen.ListStaffRequestObject) (apigen.ListStaffResponseObject, error) {
	res := apigen.ListStaff200JSONResponse{}
	err := h.inLocation(ctx, req.Brand, req.Location, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member, l dbgen.Location) error {
		rows, err := q.ListStaff(ctx, l.ID)
		if err != nil {
			return fmt.Errorf("查詢店員失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.Staff{Id: r.ID, DisplayName: r.DisplayName, EmployeeNumber: r.EmployeeNumber})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateStaff 建立店員，並指派到這家門市。
func (h *Handler) CreateStaff(ctx context.Context, req apigen.CreateStaffRequestObject) (apigen.CreateStaffResponseObject, error) {
	if err := pin.Check(req.Body.Pin); err != nil {
		return nil, err
	}
	hash := pin.Hash(req.Body.Pin)
	var id uuid.UUID
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, q *dbgen.Queries, m access.Member, l dbgen.Location) (err error) {
		id, err = q.CreateStaff(ctx, dbgen.CreateStaffParams{
			BrandID: m.BrandID, DisplayName: req.Body.DisplayName, EmployeeNumber: req.Body.EmployeeNumber, PinHash: hash,
		})
		if err != nil {
			return numberError(err)
		}
		if err := q.AssignMemberLocation(ctx, dbgen.AssignMemberLocationParams{BrandID: m.BrandID, MemberID: id, LocationID: l.ID}); err != nil {
			return fmt.Errorf("指派門市失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.StaffAdded, audit.Detail{"member": req.Body.DisplayName, "location": l.Name})
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateStaff201JSONResponse{Id: id}, nil
}

// UpdateStaff 修改店員；有帶 PIN 才會重設 PIN。
func (h *Handler) UpdateStaff(ctx context.Context, req apigen.UpdateStaffRequestObject) (apigen.UpdateStaffResponseObject, error) {
	var hash string
	if req.Body.Pin != nil {
		if err := pin.Check(*req.Body.Pin); err != nil {
			return nil, err
		}
		hash = pin.Hash(*req.Body.Pin)
	}
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, q *dbgen.Queries, m access.Member, l dbgen.Location) error {
		if _, err := getStaff(ctx, q, req.Member, l.ID); err != nil {
			return err
		}
		if err := q.UpdateStaff(ctx, dbgen.UpdateStaffParams{
			ID: req.Member, DisplayName: req.Body.DisplayName, EmployeeNumber: req.Body.EmployeeNumber,
		}); err != nil {
			return numberError(err)
		}
		if hash == "" {
			return nil
		}
		if err := q.SetPIN(ctx, dbgen.SetPINParams{ID: req.Member, EmployeeNumber: req.Body.EmployeeNumber, PinHash: hash}); err != nil {
			return numberError(err)
		}
		return audit.Record(ctx, tx, m, audit.StaffPINReset, audit.Detail{"member": req.Body.DisplayName})
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateStaff204Response{}, nil
}

// RemoveStaff 移除店員，正在裝置上操作的話會立刻失效。
func (h *Handler) RemoveStaff(ctx context.Context, req apigen.RemoveStaffRequestObject) (apigen.RemoveStaffResponseObject, error) {
	err := h.inLocation(ctx, req.Brand, req.Location, func(tx pgx.Tx, q *dbgen.Queries, m access.Member, l dbgen.Location) error {
		name, err := getStaff(ctx, q, req.Member, l.ID)
		if err != nil {
			return err
		}
		if err := q.DeleteMember(ctx, req.Member); err != nil {
			return fmt.Errorf("移除店員失敗：%w", err)
		}
		return audit.Record(ctx, tx, m, audit.MemberRemoved, audit.Detail{"member": name, "role": string(dbgen.MemberRoleStaff)})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RemoveStaff204Response{}, nil
}

func getStaff(ctx context.Context, q *dbgen.Queries, id, locationID uuid.UUID) (string, error) {
	r, err := q.GetStaff(ctx, dbgen.GetStaffParams{ID: id, LocationID: locationID})
	if isNoRows(err) {
		return "", apierr.NotFound("staff not found")
	}
	if err != nil {
		return "", fmt.Errorf("查詢店員失敗：%w", err)
	}
	return r.DisplayName, nil
}

// GetMyPin 回傳登入的人自己的員工編號；還沒設定時沒有這個欄位。
func (h *Handler) GetMyPin(ctx context.Context, req apigen.GetMyPinRequestObject) (apigen.GetMyPinResponseObject, error) {
	var res apigen.GetMyPin200JSONResponse
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, m access.Member) (err error) {
		res.EmployeeNumber, err = dbgen.New(tx).GetEmployeeNumber(ctx, m.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetMyPin 讓管理者與店長設定自己在門市裝置上使用的員工編號與 PIN。
func (h *Handler) SetMyPin(ctx context.Context, req apigen.SetMyPinRequestObject) (apigen.SetMyPinResponseObject, error) {
	if err := pin.Check(req.Body.Pin); err != nil {
		return nil, err
	}
	hash := pin.Hash(req.Body.Pin)
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, m access.Member) error {
		return numberError(dbgen.New(tx).SetPIN(ctx, dbgen.SetPINParams{ID: m.ID, EmployeeNumber: req.Body.EmployeeNumber, PinHash: hash}))
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetMyPin204Response{}, nil
}

func numberError(err error) error {
	if database.ViolatesUnique(err, "members_employee_number_key") {
		return apierr.Conflict("employee_number_taken", "employee number is already in use")
	}
	return err
}
