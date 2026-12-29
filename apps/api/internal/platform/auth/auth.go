// Package auth 驗證 access token，並把登入的人放進 context（ADR-0005）。
//
// 這裡只回答「這個人是誰」。他在哪個品牌有什麼權限，由資料庫的成員資料決定。
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/sync/singleflight"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
)

// Identity 是通過驗證的人。
type Identity struct {
	// Subject 是 Cognito 的使用者 ID，對應 members.cognito_sub。
	Subject string
	// Groups 是 Cognito 群組，只用來判斷平台管理者。
	Groups []string
}

// PlatformAdmins 是平台管理者的 Cognito 群組（infra/modules/persistent/cognito.tf）。
const PlatformAdmins = "platform-admin"

// InGroup 回報這個人是否在某個 Cognito 群組。
func (i Identity) InGroup(group string) bool { return slices.Contains(i.Groups, group) }

// Verifier 驗證 access token。
type Verifier struct {
	issuer, clientID string

	verifier atomic.Pointer[oidc.IDTokenVerifier]
	loading  singleflight.Group
}

// issuerTimeout 是每次連線到登入服務的上限。它沒有回應時要快點失敗，不能讓所有後台請求一直等。
const issuerTimeout = 5 * time.Second

// NewVerifier 建立 Verifier。這時還不會連到登入服務，第一次驗證時才讀取它的設定與公鑰，
// 所以登入服務暫時連不上時 API 仍然能啟動。
func NewVerifier(issuer, clientID string) *Verifier {
	return &Verifier{issuer: issuer, clientID: clientID}
}

func (v *Verifier) load(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	if verifier := v.verifier.Load(); verifier != nil {
		return verifier, nil
	}
	// 同時進來的請求共用一次連線。各自排隊的話，前面每失敗一次，後面的人就多等一次逾時。
	result := v.loading.DoChan("", func() (any, error) {
		// 之後更新公鑰會沿用這個 context，所以不能用會隨著請求結束而取消的那一個。
		background := oidc.ClientContext(context.WithoutCancel(ctx), &http.Client{Timeout: issuerTimeout})
		provider, err := oidc.NewProvider(background, v.issuer)
		if err != nil {
			return nil, fmt.Errorf("讀取登入服務的設定失敗：%w", err)
		}
		// Cognito 的 access token 沒有 aud，client ID 放在 client_id，由 Verify 自己檢查。
		v.verifier.Store(provider.Verifier(&oidc.Config{SkipClientIDCheck: true}))
		return nil, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-result:
		return v.verifier.Load(), r.Err
	}
}

// Verify 檢查簽章、發行者、期限，以及這是發給我們的 access token。
func (v *Verifier) Verify(ctx context.Context, raw string) (Identity, error) {
	verifier, err := v.load(ctx)
	if err != nil {
		return Identity{}, err
	}
	token, err := verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, apierr.Unauthorized("invalid access token")
	}
	var claims struct {
		TokenUse string   `json:"token_use"`
		ClientID string   `json:"client_id"`
		Groups   []string `json:"cognito:groups"`
	}
	if err := token.Claims(&claims); err != nil {
		return Identity{}, apierr.Unauthorized("invalid access token")
	}
	// ID token 是給前端看的身分資料，不能拿來呼叫 API。
	if claims.TokenUse != "access" || claims.ClientID != v.clientID || token.Subject == "" {
		return Identity{}, apierr.Unauthorized("not an access token for this API")
	}
	return Identity{Subject: token.Subject, Groups: claims.Groups}, nil
}

type contextKey struct{}

// WithIdentity 把登入的人放進 context。
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// FromContext 取出登入的人。只有 openapi.yaml 沒有要求登入的 API 才會取不到。
func FromContext(ctx context.Context) (Identity, error) {
	id, ok := ctx.Value(contextKey{}).(Identity)
	if !ok {
		return Identity{}, errors.New("context 裡沒有登入的人：這支 API 在 openapi.yaml 漏了 security: bearerAuth")
	}
	return id, nil
}

// FromRequest 驗證請求帶的 Authorization: Bearer <access token>。
func (v *Verifier) FromRequest(r *http.Request) (Identity, error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return Identity{}, apierr.Unauthorized("missing access token")
	}
	return v.Verify(r.Context(), token)
}
