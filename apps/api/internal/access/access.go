// Package access 判斷登入的人能不能存取某個品牌與門市。
//
// 後台 API 一律由 InBrand 或 InLocation 開始：它們確認這個人是品牌的成員，並把交易限制在該品牌（RLS）。
// 門市層級的權限由應用程式判斷（ADR-0008），也集中在這裡。
package access

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// Member 是目前操作的人在這個品牌的身分。
type Member struct {
	ID          uuid.UUID
	BrandID     uuid.UUID
	BrandSlug   string
	BrandName   string
	Role        dbgen.MemberRole
	DisplayName string
	Suspended   bool // 品牌已停用，只能讀取

	// DeviceID 在門市裝置上操作時才有值；用帳號登入後台時是零值。
	DeviceID uuid.UUID
	// deviceLocation 是裝置綁定的門市：在裝置上只能操作這一家，就算本人能管理更多門市。
	deviceLocation uuid.UUID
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

// InLocation 和 InBrand 相同，另外確認這個人能存取 locationSlug 這家門市。
func InLocation(ctx context.Context, db database.Beginner, brandSlug, locationSlug string, fn func(tx pgx.Tx, m Member, l dbgen.Location) error) error {
	return InBrand(ctx, db, brandSlug, func(tx pgx.Tx, m Member) error {
		l, err := m.Location(ctx, tx, locationSlug)
		if err != nil {
			return err
		}
		return fn(tx, m, l)
	})
}

func find(ctx context.Context, db database.Beginner, brandSlug string) (Member, error) {
	if raw, ok := auth.OperatorToken(ctx); ok {
		member, err := Operator(ctx, db, raw)
		if err == nil && member.BrandSlug != brandSlug {
			return Member{}, apierr.NotFound("brand not found")
		}
		return member, err
	}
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
				Role: r.Role, DisplayName: r.DisplayName, Suspended: r.Suspended,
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

// Locations 列出這個人能存取的門市：管理者是全部，其他人只有被指派的；在門市裝置上只有裝置所在的那一家。
func (m Member) Locations(ctx context.Context, tx pgx.Tx) ([]dbgen.Location, error) {
	q := dbgen.New(tx)
	list := func() ([]dbgen.Location, error) { return q.ListAssignedLocations(ctx, m.ID) }
	if m.Role == dbgen.MemberRoleAdmin {
		list = func() ([]dbgen.Location, error) { return q.ListLocations(ctx) }
	}
	locations, err := list()
	if m.deviceLocation != uuid.Nil {
		locations = slices.DeleteFunc(locations, func(l dbgen.Location) bool { return l.ID != m.deviceLocation })
	}
	return locations, err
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
