package member

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/access"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/audit"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
)

// 過期、用過、撤銷、亂打的 token 都回同一個錯誤，不透露是哪一種。
var errInvalidInvitation = &apierr.Error{Status: 404, Code: "invitation_invalid", Message: "invitation is invalid or expired"}

// ListInvitations 列出還沒使用也沒過期的邀請。
func (h *Handler) ListInvitations(ctx context.Context, req apigen.ListInvitationsRequestObject) (apigen.ListInvitationsResponseObject, error) {
	res := apigen.ListInvitations200JSONResponse{}
	err := h.asAdmin(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member) error {
		rows, err := q.ListPendingInvitations(ctx)
		if err != nil {
			return fmt.Errorf("查詢邀請失敗：%w", err)
		}
		for _, r := range rows {
			res = append(res, apigen.Invitation{
				Id: r.ID, Role: apigen.LoginRole(r.Role), DisplayName: r.DisplayName,
				Locations: r.LocationSlugs, ExpiresAt: r.ExpiresAt,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateInvitation 建立邀請。token 只在這個回應裡出現一次。
func (h *Handler) CreateInvitation(ctx context.Context, req apigen.CreateInvitationRequestObject) (apigen.CreateInvitationResponseObject, error) {
	var res apigen.CreateInvitation201JSONResponse
	err := h.asAdmin(ctx, req.Brand, func(tx pgx.Tx, q *dbgen.Queries, me access.Member) error {
		tok, hash := token.New(me.BrandID)
		invitation, err := q.CreateInvitation(ctx, dbgen.CreateInvitationParams{
			BrandID: me.BrandID, TokenHash: hash, Role: dbgen.MemberRole(req.Body.Role), DisplayName: req.Body.DisplayName,
		})
		if err != nil {
			return fmt.Errorf("建立邀請失敗：%w", err)
		}
		slugs := assignedLocations(req.Body.Role, req.Body.Locations)
		n, err := q.AssignInvitationLocations(ctx, dbgen.AssignInvitationLocationsParams{InvitationID: invitation.ID, Slugs: slugs})
		if err := checkAssigned(n, err, slugs); err != nil {
			return err
		}
		res = apigen.CreateInvitation201JSONResponse{Token: tok, ExpiresAt: invitation.ExpiresAt}
		return audit.Record(ctx, tx, me, audit.MemberInvited, audit.Detail{
			"member": req.Body.DisplayName, "role": string(req.Body.Role), "locations": strings.Join(slugs, ", "),
		})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// RevokeInvitation 撤銷還沒使用的邀請。
func (h *Handler) RevokeInvitation(ctx context.Context, req apigen.RevokeInvitationRequestObject) (apigen.RevokeInvitationResponseObject, error) {
	err := h.asAdmin(ctx, req.Brand, func(tx pgx.Tx, q *dbgen.Queries, me access.Member) error {
		revoked, err := q.DeletePendingInvitation(ctx, req.Invitation)
		if isNoRows(err) {
			return apierr.NotFound("invitation not found")
		}
		if err != nil {
			return fmt.Errorf("撤銷邀請失敗：%w", err)
		}
		return audit.Record(ctx, tx, me, audit.InvitationRevoked, audit.Detail{
			"member": revoked.DisplayName, "role": string(revoked.Role),
		})
	})
	if err != nil {
		return nil, err
	}
	return apigen.RevokeInvitation204Response{}, nil
}

// PreviewInvitation 讓收到連結的人在接受之前，看到是哪個品牌的什麼角色。
func (h *Handler) PreviewInvitation(ctx context.Context, req apigen.PreviewInvitationRequestObject) (apigen.PreviewInvitationResponseObject, error) {
	brandID, hash, err := token.Parse(req.Body.Token)
	if err != nil {
		return nil, errInvalidInvitation
	}
	var row dbgen.GetValidInvitationRow
	err = database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) (err error) {
		row, err = dbgen.New(tx).GetValidInvitation(ctx, hash)
		return err
	})
	if isNoRows(err) {
		return nil, errInvalidInvitation
	}
	if err != nil {
		return nil, fmt.Errorf("查詢邀請失敗：%w", err)
	}
	return apigen.PreviewInvitation200JSONResponse{
		BrandName: row.BrandName, BrandSlug: row.BrandSlug, Role: apigen.LoginRole(row.Role), DisplayName: row.DisplayName,
	}, nil
}

// AcceptInvitation 接受邀請，登入的人成為品牌的成員。
func (h *Handler) AcceptInvitation(ctx context.Context, req apigen.AcceptInvitationRequestObject) (apigen.AcceptInvitationResponseObject, error) {
	id, err := auth.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	brandID, hash, err := token.Parse(req.Body.Token)
	if err != nil {
		return nil, errInvalidInvitation
	}
	var brandSlug string
	err = database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		invitation, err := q.AcceptInvitation(ctx, hash)
		if isNoRows(err) {
			return errInvalidInvitation
		}
		if err != nil {
			return fmt.Errorf("使用邀請失敗：%w", err)
		}
		created, err := q.CreateMember(ctx, dbgen.CreateMemberParams{
			BrandID: brandID, CognitoSub: &id.Subject, Role: invitation.Role, DisplayName: invitation.DisplayName,
		})
		// 已經是成員：整個交易會還原，邀請仍然可以給別人使用。
		if database.ViolatesUnique(err, "members_brand_id_cognito_sub_key") {
			return apierr.Conflict("already_member", "you are already a member of this brand")
		}
		if err != nil {
			return fmt.Errorf("建立成員失敗：%w", err)
		}
		if err := q.CopyInvitationLocations(ctx, dbgen.CopyInvitationLocationsParams{MemberID: created.ID, InvitationID: invitation.ID}); err != nil {
			return fmt.Errorf("指派門市失敗：%w", err)
		}
		if brandSlug, err = q.GetBrandSlug(ctx, brandID); err != nil {
			return fmt.Errorf("查詢品牌失敗：%w", err)
		}
		actor := access.Member{ID: created.ID, BrandID: brandID, DisplayName: created.DisplayName}
		return audit.Record(ctx, tx, actor, audit.MemberJoined, audit.Detail{
			"member": created.DisplayName, "role": string(created.Role),
		})
	})
	if err != nil {
		return nil, err
	}
	return apigen.AcceptInvitation200JSONResponse{BrandSlug: brandSlug}, nil
}
