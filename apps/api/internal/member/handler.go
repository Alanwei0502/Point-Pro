// Package member 處理品牌的成員與邀請。
package member

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// Handler 處理成員與邀請的 API。
type Handler struct {
	db database.Beginner
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db} }

// asAdmin 確認登入的人是這個品牌的管理者，再於該品牌的交易裡執行 fn。
func (h *Handler) asAdmin(ctx context.Context, brandSlug string, fn func(tx pgx.Tx, q *dbgen.Queries, m access.Member) error) error {
	return access.InBrand(ctx, h.db, brandSlug, func(tx pgx.Tx, m access.Member) error {
		if err := m.RequireAdmin(); err != nil {
			return err
		}
		return fn(tx, dbgen.New(tx), m)
	})
}

// ListMembers 列出用帳號登入的成員（管理者與店長）。
func (h *Handler) ListMembers(ctx context.Context, req apigen.ListMembersRequestObject) (apigen.ListMembersResponseObject, error) {
	res := apigen.ListMembers200JSONResponse{}
	err := h.asAdmin(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, me access.Member) error {
		rows, err := q.ListLoginMembers(ctx)
		if err != nil {
			return fmt.Errorf("查詢成員失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.Member{
				Id: r.ID, Role: apigen.LoginRole(r.Role), DisplayName: r.DisplayName,
				Locations: r.LocationSlugs, IsMe: r.ID == me.ID,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// UpdateMember 修改成員的名稱、角色與被指派的門市。
func (h *Handler) UpdateMember(ctx context.Context, req apigen.UpdateMemberRequestObject) (apigen.UpdateMemberResponseObject, error) {
	err := h.asAdmin(ctx, req.Brand, func(tx pgx.Tx, q *dbgen.Queries, me access.Member) error {
		before, err := lockMember(ctx, q, me.BrandID, req.Member)
		if err != nil {
			return err
		}
		role := dbgen.MemberRole(req.Body.Role)
		if err := q.UpdateMember(ctx, dbgen.UpdateMemberParams{ID: before.ID, Role: role, DisplayName: req.Body.DisplayName}); err != nil {
			return fmt.Errorf("修改成員失敗：%w", err)
		}
		if err := requireAdminLeft(ctx, q); err != nil {
			return err
		}
		if err := q.ClearMemberLocations(ctx, before.ID); err != nil {
			return fmt.Errorf("清除門市指派失敗：%w", err)
		}
		slugs := assignedLocations(req.Body.Role, req.Body.Locations)
		n, err := q.AssignMemberLocations(ctx, dbgen.AssignMemberLocationsParams{MemberID: before.ID, Slugs: slugs})
		if err := checkAssigned(n, err, slugs); err != nil {
			return err
		}

		if role != before.Role {
			if err := audit.Record(ctx, tx, me, audit.MemberRoleChanged, audit.Detail{
				"member": req.Body.DisplayName, "from": string(before.Role), "to": string(role),
			}); err != nil {
				return err
			}
		}
		if !slices.Equal(slugs, before.LocationSlugs) {
			return audit.Record(ctx, tx, me, audit.MemberLocationsChanged, audit.Detail{
				"member": req.Body.DisplayName,
				"from":   strings.Join(before.LocationSlugs, ", "), "to": strings.Join(slugs, ", "),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateMember204Response{}, nil
}

// RemoveMember 移除成員。
func (h *Handler) RemoveMember(ctx context.Context, req apigen.RemoveMemberRequestObject) (apigen.RemoveMemberResponseObject, error) {
	err := h.asAdmin(ctx, req.Brand, func(tx pgx.Tx, q *dbgen.Queries, me access.Member) error {
		target, err := lockMember(ctx, q, me.BrandID, req.Member)
		if err != nil {
			return err
		}
		if err := q.DeleteMember(ctx, target.ID); err != nil {
			return fmt.Errorf("移除成員失敗：%w", err)
		}
		if err := requireAdminLeft(ctx, q); err != nil {
			return err
		}
		return audit.Record(ctx, tx, me, audit.MemberRemoved, audit.Detail{
			"member": target.DisplayName, "role": string(target.Role),
		})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RemoveMember204Response{}, nil
}

// lockMember 鎖住品牌的成員異動，再讀取目標成員。鎖要在讀取之前，讀到的才是最新的狀態。
func lockMember(ctx context.Context, q *dbgen.Queries, brandID, memberID uuid.UUID) (dbgen.ListLoginMembersRow, error) {
	if err := q.LockBrand(ctx, brandID); err != nil {
		return dbgen.ListLoginMembersRow{}, fmt.Errorf("鎖定品牌失敗：%w", err)
	}
	rows, err := q.ListLoginMembers(ctx)
	if err != nil {
		return dbgen.ListLoginMembersRow{}, fmt.Errorf("查詢成員失敗：%w", err)
	}
	i := slices.IndexFunc(rows, func(r dbgen.ListLoginMembersRow) bool { return r.ID == memberID })
	if i < 0 {
		return dbgen.ListLoginMembersRow{}, apierr.NotFound("member not found")
	}
	return rows[i], nil
}

// requireAdminLeft 在異動之後檢查：品牌至少要有一位管理者。失敗時整個交易會還原。
func requireAdminLeft(ctx context.Context, q *dbgen.Queries) error {
	n, err := q.CountAdmins(ctx)
	if err != nil {
		return fmt.Errorf("計算管理者人數失敗：%w", err)
	}
	if n == 0 {
		return apierr.Conflict("last_admin", "a brand must have at least one admin")
	}
	return nil
}

// assignedLocations 整理要指派的門市：去除重複並排序。管理者能存取所有門市，不需要指派。
func assignedLocations(role apigen.LoginRole, slugs []string) []string {
	if role == apigen.LoginRoleAdmin {
		return []string{}
	}
	sorted := slices.Sorted(slices.Values(slugs))
	return append([]string{}, slices.Compact(sorted)...)
}

func checkAssigned(assigned int64, err error, slugs []string) error {
	if err != nil {
		return fmt.Errorf("指派門市失敗：%w", err)
	}
	if assigned != int64(len(slugs)) {
		return apierr.Invalid("unknown_location", "some locations do not exist")
	}
	return nil
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
