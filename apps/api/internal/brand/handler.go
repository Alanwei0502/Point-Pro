// Package brand 處理品牌與門市。
package brand

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/subscription"
)

// Handler 處理 /brands 底下的品牌與門市 API。
type Handler struct {
	db database.Beginner
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db} }

// CreateBrand 開店：建立品牌與第一家門市，登入的人成為管理者。
func (h *Handler) CreateBrand(ctx context.Context, req apigen.CreateBrandRequestObject) (apigen.CreateBrandResponseObject, error) {
	id, err := auth.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkBrandSlug(req.Body.Slug); err != nil {
		return nil, err
	}
	if err := checkLocationSlug(req.Body.Location.Slug); err != nil {
		return nil, err
	}

	// 先產生 ID 並設成目前的品牌，RLS 才會允許新增這個品牌。
	brandID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("產生品牌 ID 失敗：%w", err)
	}
	err = database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.CreateBrand(ctx, dbgen.CreateBrandParams{ID: brandID, Slug: req.Body.Slug, Name: req.Body.Name}); err != nil {
			return slugError(err, "brands_slug_key")
		}
		if _, err := q.CreateLocation(ctx, dbgen.CreateLocationParams{
			BrandID: brandID, Slug: req.Body.Location.Slug, Name: req.Body.Location.Name,
		}); err != nil {
			return fmt.Errorf("建立第一家門市失敗：%w", err)
		}
		if _, err := q.CreateMember(ctx, dbgen.CreateMemberParams{
			BrandID: brandID, CognitoSub: &id.Subject, Role: dbgen.MemberRoleAdmin, DisplayName: req.Body.DisplayName,
		}); err != nil {
			return fmt.Errorf("建立管理者失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateBrand201Response{}, nil
}

// GetBrand 回傳品牌、目前操作的人的身分，以及他能存取的門市。
func (h *Handler) GetBrand(ctx context.Context, req apigen.GetBrandRequestObject) (apigen.GetBrandResponseObject, error) {
	var res apigen.GetBrand200JSONResponse
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, m access.Member) error {
		locations, err := m.Locations(ctx, tx)
		if err != nil {
			return fmt.Errorf("查詢門市失敗：%w", err)
		}
		res = apigen.GetBrand200JSONResponse{
			Slug: m.BrandSlug, Name: m.BrandName, Role: apigen.MemberRole(m.Role), DisplayName: m.DisplayName, Suspended: m.Suspended,
			Locations: make([]apigen.Location, 0, len(locations)),
		}
		for _, l := range locations {
			res.Locations = append(res.Locations, toLocation(l))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateLocation 新增門市，數量受方案限制。
func (h *Handler) CreateLocation(ctx context.Context, req apigen.CreateLocationRequestObject) (apigen.CreateLocationResponseObject, error) {
	var created dbgen.Location
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, m access.Member) (err error) {
		if err := m.RequireAdmin(); err != nil {
			return err
		}
		if err := checkLocationSlug(req.Body.Slug); err != nil {
			return err
		}
		if err := subscription.RequireLocationQuota(ctx, tx, m.BrandID); err != nil {
			return err
		}
		created, err = dbgen.New(tx).CreateLocation(ctx, dbgen.CreateLocationParams{
			BrandID: m.BrandID, Slug: req.Body.Slug, Name: req.Body.Name,
		})
		return slugError(err, "locations_brand_id_slug_key")
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateLocation201JSONResponse(toLocation(created)), nil
}

// UpdateLocation 修改門市名稱。代稱不能改：它會印在顧客看到的網址與 QR code 上。
func (h *Handler) UpdateLocation(ctx context.Context, req apigen.UpdateLocationRequestObject) (apigen.UpdateLocationResponseObject, error) {
	var updated dbgen.Location
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, m access.Member) error {
		if err := m.RequireAdmin(); err != nil {
			return err
		}
		location, err := m.Location(ctx, tx, req.Location)
		if err != nil {
			return err
		}
		updated, err = dbgen.New(tx).RenameLocation(ctx, dbgen.RenameLocationParams{ID: location.ID, Name: req.Body.Name})
		return err
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateLocation200JSONResponse(toLocation(updated)), nil
}

func toLocation(l dbgen.Location) apigen.Location {
	return apigen.Location{Slug: l.Slug, Name: l.Name}
}

func slugError(err error, constraint string) error {
	if database.ViolatesUnique(err, constraint) {
		return apierr.Conflict("slug_taken", "slug is already in use")
	}
	return err
}
