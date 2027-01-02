package httpserver_test

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// 透過完整的 router 打 /healthz，確認路由、產生的程式碼與 handler 接得起來。
func TestGetHealthz(t *testing.T) {
	api := apitest.WithoutDB(t)
	body := apitest.Want[apigen.Health](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/healthz"})
	if body.Status != apigen.HealthStatusOK || body.Version != "test-version" {
		t.Errorf("內容不正確：%+v", body)
	}
}

func TestGetReadyz(t *testing.T) {
	api := apitest.New(t)
	ready := apitest.Request{Method: "GET", Path: "/readyz"}
	apitest.Want[apigen.Health](t, api, http.StatusOK, ready)

	conns := make([]*pgxpool.Conn, api.DB.App.Config().MaxConns)
	for i := range conns {
		conn, err := api.DB.App.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release() // 中途失敗也要歸還，否則關閉連線池時會一直等。
		conns[i] = conn
	}
	apitest.WantError(t, api, http.StatusServiceUnavailable, "not_ready", ready)
	apitest.Want[apigen.Health](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/healthz"})
	for _, conn := range conns {
		conn.Release()
	}
	apitest.Want[apigen.Health](t, api, http.StatusOK, ready)
}

func TestUnknownRouteReturns404(t *testing.T) {
	rec := apitest.WithoutDB(t).Do(t, apitest.Request{Method: "GET", Path: "/nope"})
	if rec.Code != http.StatusNotFound {
		t.Errorf("不存在的路徑應該回 404，收到 %d", rec.Code)
	}
}

func TestRequestsAreValidatedAgainstTheSpec(t *testing.T) {
	api := apitest.WithoutDB(t) // 在碰資料庫之前就會被擋下來。

	t.Run("需要登入", func(t *testing.T) {
		apitest.WantError(t, api, http.StatusUnauthorized, "unauthorized", apitest.Request{Method: "GET", Path: "/me"})
	})
	for name, body := range map[string]any{
		"沒有內容":      nil,
		"缺少必填欄位":    map[string]any{"slug": "sushi-go"},
		"代稱格式不正確":   newBrand("Sushi Go", "壽司"),
		"名稱只有空白":    newBrand("sushi-go", "  "),
		"名稱超過 50 字": newBrand("sushi-go", string(make([]rune, 51))),
	} {
		t.Run(name, func(t *testing.T) {
			apitest.WantError(t, api, http.StatusBadRequest, "invalid_request",
				apitest.Request{Method: "POST", Path: "/brands", As: "amy@example.com", Body: body})
		})
	}
}

func newBrand(slug, name string) map[string]any {
	return map[string]any{
		"slug": slug, "name": name, "displayName": "Amy",
		"location": map[string]any{"slug": "main", "name": "總店"},
	}
}
