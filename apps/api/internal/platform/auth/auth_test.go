package auth_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devidp"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
)

const clientID = "point-pro"

func newIDP(t *testing.T, clientID string) (*devidp.Server, string) {
	t.Helper()
	// 網址要等伺服器啟動才知道，所以先放一個轉接的 handler。
	var idp *devidp.Server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { idp.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	idp, err := devidp.New(devidp.Config{Issuer: srv.URL, PublicURL: srv.URL, ClientID: clientID})
	if err != nil {
		t.Fatal(err)
	}
	return idp, srv.URL
}

func TestVerify(t *testing.T) {
	idp, issuer := newIDP(t, clientID)
	user := devidp.User{Email: "amy@example.com", PlatformAdmin: true}
	token, err := idp.AccessToken(user)
	if err != nil {
		t.Fatal(err)
	}

	id, err := auth.NewVerifier(issuer, clientID).Verify(t.Context(), token)
	if err != nil {
		t.Fatalf("有效的 access token 應該通過：%v", err)
	}
	if id.Subject != user.Subject() {
		t.Errorf("subject 不正確：%q", id.Subject)
	}
	if !id.InGroup("platform-admin") || id.InGroup("other") {
		t.Errorf("群組不正確：%v", id.Groups)
	}
}

func TestVerifyRejects(t *testing.T) {
	idp, issuer := newIDP(t, clientID)
	user := devidp.User{Email: "amy@example.com"}
	must := func(token string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	access := must(idp.AccessToken(user))
	stranger, _ := newIDP(t, clientID)

	for name, tc := range map[string]struct{ clientID, token string }{
		"不是 JWT":             {clientID, "abc"},
		"拿 ID token 來呼叫 API": {clientID, must(idp.IDToken(user, ""))},
		"發給別的應用程式的 token":    {"another-app", access},
		"別人簽的 token":         {clientID, must(stranger.AccessToken(user))},
		"簽章被改過":              {clientID, access[:len(access)-4] + "AAAA"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := auth.NewVerifier(issuer, tc.clientID).Verify(t.Context(), tc.token)
			var e *apierr.Error
			if !errors.As(err, &e) || e.Status != http.StatusUnauthorized {
				t.Errorf("應該回 401，實際 %v", err)
			}
		})
	}
}
