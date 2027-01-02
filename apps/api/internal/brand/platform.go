package brand

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// ListPlatformBrands 讓平台管理者查看所有品牌。
func (h *Handler) ListPlatformBrands(ctx context.Context, _ apigen.ListPlatformBrandsRequestObject) (apigen.ListPlatformBrandsResponseObject, error) {
	res := apigen.ListPlatformBrands200JSONResponse{}
	err := h.asPlatformAdmin(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListPlatformBrands(ctx)
		if err != nil {
			return fmt.Errorf("查詢品牌失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.PlatformBrand{
				Slug: r.Slug, Name: r.Name, CreatedAt: r.CreatedAt,
				LocationCount: int(r.LocationCount), Suspended: r.SuspendedAt != nil,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetSuspension 停用或重新啟用品牌。停用的效果見 database.InBrand。
func (h *Handler) SetSuspension(ctx context.Context, req apigen.SetSuspensionRequestObject) (apigen.SetSuspensionResponseObject, error) {
	err := h.asPlatformAdmin(ctx, func(q *dbgen.Queries) error {
		found, err := q.SetBrandSuspended(ctx, dbgen.SetBrandSuspendedParams{Slug: req.Brand, Suspend: req.Body.Suspended})
		if err != nil {
			return fmt.Errorf("變更停用狀態失敗：%w", err)
		}
		if !found {
			return apierr.NotFound("brand not found")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return apigen.SetSuspension204Response{}, nil
}

func (h *Handler) asPlatformAdmin(ctx context.Context, fn func(q *dbgen.Queries) error) error {
	id, err := auth.FromContext(ctx)
	if err != nil {
		return err
	}
	if !id.InGroup(auth.PlatformAdmins) {
		return apierr.Forbidden("platform admin only")
	}
	return database.AsPlatformAdmin(ctx, h.db, func(tx pgx.Tx) error { return fn(dbgen.New(tx)) })
}
