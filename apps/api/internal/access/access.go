// Package access 判斷登入的人能不能存取某個品牌與門市。
//
// 後台 API 一律由 InBrand 開始：它確認這個人是品牌的成員，並把交易限制在該品牌（RLS）。
// 門市層級的權限由應用程式判斷（ADR-0008），也集中在這裡。
package access

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// Member 是目前操作的人在這個品牌的身分。
type Member struct {
	ID          uuid.UUID
	BrandID     uuid.UUID
	BrandSlug   string
	BrandName   string
	Role        dbgen.MemberRole
	DisplayName string
}

// InBrand 確認登入的人是 brandSlug 的成員，再於該品牌的交易裡執行 fn。
// 品牌不存在和不是成員都回 404，不透露品牌是否存在。
func InBrand(ctx context.Context, db database.Beginner, brandSlug string, fn func(tx pgx.Tx, m Member) error) error {
	member, err := find(ctx, db, brandSlug)
	if err != nil {
		return err
	}
	return database.InBrand(ctx, db, member.BrandID, func(tx pgx.Tx) error { return fn(tx, member) })
}

func find(ctx context.Context, db database.Beginner, brandSlug string) (Member, error) {
	id, err := auth.FromContext(ctx)
	if err != nil {
		return Member{}, err
	}
	var rows []dbgen.MyMembership
	err = database.AsUser(ctx, db, id.Subject, func(tx pgx.Tx) (err error) {
		rows, err = dbgen.New(tx).ListMyMemberships(ctx)
		return err
	})
	if err != nil {
		return Member{}, fmt.Errorf("查詢成員資料失敗：%w", err)
	}
	for _, r := range rows {
		if r.BrandSlug == brandSlug {
			return Member{
				ID: r.MemberID, BrandID: r.BrandID, BrandSlug: r.BrandSlug, BrandName: r.BrandName,
				Role: r.Role, DisplayName: r.DisplayName,
			}, nil
		}
	}
	return Member{}, apierr.NotFound("brand not found")
}

// RequireAdmin 限定管理者才能執行。
func (m Member) RequireAdmin() error {
	if m.Role != dbgen.MemberRoleAdmin {
		return apierr.Forbidden("admin only")
	}
	return nil
}

// Locations 列出這個人能存取的門市：管理者是全部，其他人只有被指派的。
func (m Member) Locations(ctx context.Context, tx pgx.Tx) ([]dbgen.Location, error) {
	q := dbgen.New(tx)
	if m.Role == dbgen.MemberRoleAdmin {
		return q.ListLocations(ctx)
	}
	return q.ListAssignedLocations(ctx, m.ID)
}

// Location 取得這個人能存取的一家門市；不存在和沒有權限都回 404。
func (m Member) Location(ctx context.Context, tx pgx.Tx, slug string) (dbgen.Location, error) {
	locations, err := m.Locations(ctx, tx)
	if err != nil {
		return dbgen.Location{}, fmt.Errorf("查詢門市失敗：%w", err)
	}
	for _, l := range locations {
		if l.Slug == slug {
			return l, nil
		}
	}
	return dbgen.Location{}, apierr.NotFound("location not found")
}
