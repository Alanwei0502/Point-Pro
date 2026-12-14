package httpserver

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
)

func newTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil)) // 測試時不輸出 log
	return NewRouter(Deps{Logger: logger, Version: "test-version"})
}

// 透過完整的 router 打 /healthz，確認路由、產生的程式碼與 handler 接得起來。
func TestGetHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)

	newTestRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("狀態碼應該是 200，收到 %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type 應該是 application/json，收到 %q", ct)
	}

	var body apigen.Health
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("回應不是合法的 JSON：%v", err)
	}
	if body.Status != apigen.HealthStatusOK {
		t.Errorf("status 應該是 ok，收到 %q", body.Status)
	}
	if body.Version != "test-version" {
		t.Errorf("version 應該是 test-version，收到 %q", body.Version)
	}
}

func TestUnknownRouteReturns404(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nope", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("不存在的路徑應該回 404，收到 %d", rec.Code)
	}
}
