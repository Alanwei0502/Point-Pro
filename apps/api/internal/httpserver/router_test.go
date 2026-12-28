package httpserver_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devidp"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/httpserver"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database/dbtest"
)

// testAPI 是接上本機登入服務的完整 API。
type testAPI struct {
	router *gin.Engine
	idp    *devidp.Server
}

func newTestAPI(t *testing.T, db database.Beginner) testAPI {
	t.Helper()
	gin.SetMode(gin.TestMode)

	var idp *devidp.Server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { idp.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	idp, err := devidp.New(devidp.Config{Issuer: srv.URL, PublicURL: srv.URL, ClientID: "point-pro"})
	if err != nil {
		t.Fatal(err)
	}

	router, err := httpserver.NewRouter(httpserver.Deps{
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)), // 測試時不輸出 log
		Version:  "test-version",
		DB:       db,
		Verifier: auth.NewVerifier(srv.URL, "point-pro"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return testAPI{router: router, idp: idp}
}

// get 送出 GET 請求；email 是空字串時不帶 access token。
func (a testAPI) get(t *testing.T, path, email string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	if email != "" {
		token, err := a.idp.AccessToken(devidp.User{Email: email})
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("回應不是合法的 JSON：%v（%s）", err, rec.Body)
	}
	return body
}

// 透過完整的 router 打 /healthz，確認路由、產生的程式碼與 handler 接得起來。
func TestGetHealthz(t *testing.T) {
	rec := newTestAPI(t, nil).get(t, "/healthz", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("狀態碼應該是 200，收到 %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type 應該是 application/json，收到 %q", ct)
	}
	body := decode[apigen.Health](t, rec)
	if body.Status != apigen.HealthStatusOK || body.Version != "test-version" {
		t.Errorf("內容不正確：%+v", body)
	}
}

func TestUnknownRouteReturns404(t *testing.T) {
	if rec := newTestAPI(t, nil).get(t, "/nope", ""); rec.Code != http.StatusNotFound {
		t.Errorf("不存在的路徑應該回 404，收到 %d", rec.Code)
	}
}

func TestMeRequiresLogin(t *testing.T) {
	rec := newTestAPI(t, nil).get(t, "/me", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("沒有登入應該回 401，收到 %d", rec.Code)
	}
	if body := decode[apigen.Error](t, rec); body.Code != "unauthorized" {
		t.Errorf("錯誤代碼應該是 unauthorized，收到 %q", body.Code)
	}
}

func TestMeListsOnlyMyBrands(t *testing.T) {
	db := dbtest.New(t)
	api := newTestAPI(t, db.App)
	amy, ben := devidp.User{Email: "amy@example.com"}, devidp.User{Email: "ben@example.com"}
	_, err := db.Admin.Exec(t.Context(), `
		WITH a AS (INSERT INTO brands (slug, name) VALUES ('amy-shop', 'A') RETURNING id),
		     s AS (INSERT INTO brands (slug, name) VALUES ('shared', 'B') RETURNING id)
		INSERT INTO members (brand_id, cognito_sub, role, display_name)
		SELECT id, $1, 'admin'::member_role, 'Amy' FROM a
		UNION ALL SELECT id, $1, 'manager', 'Amy' FROM s
		UNION ALL SELECT id, $2, 'admin', 'Ben' FROM s`, amy.Subject(), ben.Subject())
	if err != nil {
		t.Fatal(err)
	}

	for email, want := range map[string]map[string]apigen.MemberRole{
		amy.Email:         {"amy-shop": "admin", "shared": "manager"},
		ben.Email:         {"shared": "admin"},
		"new@example.com": {},
	} {
		rec := api.get(t, "/me", email)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s：狀態碼應該是 200，收到 %d（%s）", email, rec.Code, rec.Body)
		}
		got := decode[apigen.Me](t, rec).Memberships
		if len(got) != len(want) {
			t.Errorf("%s：預期 %d 個品牌，收到 %v", email, len(want), got)
		}
		for _, m := range got {
			if want[m.BrandSlug] != m.Role {
				t.Errorf("%s 在 %s 的角色應該是 %q，收到 %q", email, m.BrandSlug, want[m.BrandSlug], m.Role)
			}
		}
	}
}
