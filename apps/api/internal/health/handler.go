// Package health 實作健康檢查。
package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

// readyTimeout 是檢查資料庫最多等多久。連線池用完時會等不到連線，也算不正常。
const readyTimeout = 2 * time.Second

// Handler 處理 /healthz 與 /readyz。
type Handler struct {
	version string
	db      database.Beginner
}

// NewHandler 建立 Handler；version 是建置時注入的版本字串。
func NewHandler(version string, db database.Beginner) *Handler {
	return &Handler{version: version, db: db}
}

// GetHealthz 只代表程序有在執行。
func (h *Handler) GetHealthz(_ context.Context, _ apigen.GetHealthzRequestObject) (apigen.GetHealthzResponseObject, error) {
	return apigen.GetHealthz200JSONResponse{Status: apigen.HealthStatusOK, Version: h.version}, nil
}

// GetReadyz 代表真的能服務：拿得到連線，也查得到資料庫。
func (h *Handler) GetReadyz(ctx context.Context, _ apigen.GetReadyzRequestObject) (apigen.GetReadyzResponseObject, error) {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	err := pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
		_, err := dbgen.New(tx).Ping(ctx)
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "database is not ready", "error", err)
		return nil, &apierr.Error{Status: http.StatusServiceUnavailable, Code: "not_ready", Message: "database is not ready"}
	}
	return apigen.GetReadyz200JSONResponse{Status: apigen.HealthStatusOK, Version: h.version}, nil
}
