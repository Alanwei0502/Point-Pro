package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
)

// Operator 由操作憑證找出門市裝置上目前操作的人。
func Operator(ctx context.Context, db database.Beginner, raw string) (Member, error) {
	expired := apierr.Unauthorized("operator session is no longer valid")
	brandID, hash, err := token.Parse(raw)
	if err != nil {
		return Member{}, expired
	}
	var row dbgen.GetOperatorRow
	err = database.InBrand(ctx, db, brandID, func(tx pgx.Tx) (err error) {
		row, err = dbgen.New(tx).GetOperator(ctx, hash)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, expired
	}
	if err != nil {
		return Member{}, fmt.Errorf("查詢操作者失敗：%w", err)
	}
	return Member{
		ID: row.ID, BrandID: row.BrandID, BrandSlug: row.BrandSlug, BrandName: row.BrandName,
		Role: row.Role, DisplayName: row.DisplayName,
		DeviceID: row.DeviceID, deviceLocation: row.LocationID,
	}, nil
}
