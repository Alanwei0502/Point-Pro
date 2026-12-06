// Package health 實作健康檢查。
package health

import (
	"context"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
)

// Handler 處理 /healthz。
type Handler struct {
	version string
}

// NewHandler 建立 Handler；version 是建置時注入的版本字串。
func NewHandler(version string) *Handler {
	return &Handler{version: version}
}

// GetHealthz 實作 openapi.yaml 的 getHealthz。
// 參數與回傳型別都由 oapi-codegen 產生，所以回應的格式不可能和契約不一致。
func (h *Handler) GetHealthz(_ context.Context, _ apigen.GetHealthzRequestObject) (apigen.GetHealthzResponseObject, error) {
	return apigen.GetHealthz200JSONResponse{
		Status:  apigen.HealthStatusOK,
		Version: h.version,
	}, nil
}
