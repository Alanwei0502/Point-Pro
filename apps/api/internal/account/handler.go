// Package account 處理登入的人自己的資料。
package account

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// Handler 處理 /me。
type Handler struct {
	db database.Beginner
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner) *Handler { return &Handler{db: db} }

// GetMe 實作 openapi.yaml 的 getMe。
func (h *Handler) GetMe(ctx context.Context, _ apigen.GetMeRequestObject) (apigen.GetMeResponseObject, error) {
	id, err := auth.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []dbgen.MyMembership
	err = database.AsUser(ctx, h.db, id.Subject, func(tx pgx.Tx) (err error) {
		rows, err = dbgen.New(tx).ListMyMemberships(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("查詢所屬品牌失敗：%w", err)
	}

	memberships := make([]apigen.Membership, 0, len(rows))
	for _, r := range rows {
		memberships = append(memberships, apigen.Membership{
			BrandSlug:   r.BrandSlug,
			BrandName:   r.BrandName,
			Role:        apigen.MemberRole(r.Role),
			DisplayName: r.DisplayName,
		})
	}
	return apigen.GetMe200JSONResponse{Memberships: memberships, PlatformAdmin: id.InGroup(auth.PlatformAdmins)}, nil
}
