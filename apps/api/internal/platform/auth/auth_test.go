package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

func TestVerifyDoesNotHangWithTheIssuer(t *testing.T) {
	stop := make(chan struct{})
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
		<-stop
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(stop) })
	v := auth.NewVerifier(srv.URL, clientID)

	// 請求自己取消時馬上結束，不等登入服務。
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := v.Verify(ctx, "token"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("應該隨著請求取消，實際 %v", err)
	}

	// 其他人共用同一次連線，一起在上限時間內失敗，而且不能當成「登入失效」。
	start := time.Now()
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			_, err := v.Verify(t.Context(), "token")
			var e *apierr.Error
			if err == nil || errors.As(err, &e) {
				t.Errorf("應該是伺服器錯誤，實際 %v", err)
			}
		})
	}
	wg.Wait()
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("等太久：%v", d)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("應該只連線一次，實際 %d 次", n)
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
