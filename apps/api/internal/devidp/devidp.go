// Package devidp 是只在本機與測試使用的登入服務，行為和 Cognito 相同（ADR-0005）。
//
// 任何人輸入 email 就能登入，不檢查密碼，所以絕對不能放到正式環境：
// 正式環境的映像檔只編譯 cmd/api，不會包含這個 package。
//
// 照 Cognito 實作的部分：Authorization Code + PKCE、refresh token、JWKS，
// 以及 access token 用 client_id 與 token_use，而不是標準的 aud。
package devidp

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/google/uuid"
)

// DemoAdmin 是示範品牌「ABC熱炒」管理者的 email，資料由 make seed 建立（見 package devseed）。
const DemoAdmin = "admin@example.com"

const (
	tokenTTL = time.Hour
	codeTTL  = time.Minute
	keyID    = "devidp"
)

// Config 是登入服務的設定。
type Config struct {
	// Issuer 是其他服務在伺服器端連過來的網址，也是 token 的 iss。
	Issuer string
	// PublicURL 是瀏覽器看得到的網址；在 Docker Compose 裡和 Issuer 不同。
	PublicURL    string
	ClientID     string
	ClientSecret string
	// RedirectURIs 是允許的登入後回跳網址。
	RedirectURIs []string
	// LogoutURIs 是允許的登出後回跳網址。
	LogoutURIs []string
}

// User 是登入的人。
type User struct {
	Email string
	// PlatformAdmin 對應 Cognito 的 platform-admin 群組。
	PlatformAdmin bool
}

// Subject 由 email 算出固定的 ID：登入服務重新啟動後，同一個 email 仍然是同一個人。
func (u User) Subject() string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("devidp:"+u.Email)).String()
}

type grant struct {
	user      User
	redirect  string
	challenge string
	nonce     string
	expires   time.Time
}

// Server 是登入服務。登入狀態都在記憶體，重新啟動後要重新登入。
type Server struct {
	cfg    Config
	key    *rsa.PrivateKey
	signer jose.Signer
	mux    *http.ServeMux

	mu      sync.Mutex
	codes   map[string]grant
	refresh map[string]User
}

// New 建立登入服務，每次都產生新的簽章金鑰。
func New(cfg Config) (*Server, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("產生簽章金鑰失敗：%w", err)
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: keyID}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return nil, fmt.Errorf("建立 signer 失敗：%w", err)
	}

	s := &Server{cfg: cfg, key: key, signer: signer, mux: http.NewServeMux(),
		codes: map[string]grant{}, refresh: map[string]User{}}
	s.mux.HandleFunc("GET /.well-known/openid-configuration", s.discovery)
	s.mux.HandleFunc("GET /.well-known/jwks.json", s.jwks)
	s.mux.HandleFunc("GET /oauth2/authorize", s.loginPage)
	s.mux.HandleFunc("POST /oauth2/authorize", s.login)
	s.mux.HandleFunc("POST /oauth2/token", s.token)
	s.mux.HandleFunc("GET /logout", s.logout)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// AccessToken 直接發一個 access token，給測試使用。
func (s *Server) AccessToken(u User) (string, error) {
	return s.sign(u, map[string]any{"token_use": "access", "client_id": s.cfg.ClientID, "scope": "openid email"})
}

// IDToken 直接發一個 ID token，給測試使用。
func (s *Server) IDToken(u User, nonce string) (string, error) {
	claims := map[string]any{"token_use": "id", "aud": s.cfg.ClientID, "email": u.Email, "email_verified": true}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	return s.sign(u, claims)
}

func (s *Server) sign(u User, claims map[string]any) (string, error) {
	now := time.Now()
	claims["iss"] = s.cfg.Issuer
	claims["sub"] = u.Subject()
	claims["iat"] = now.Unix()
	claims["exp"] = now.Add(tokenTTL).Unix()
	if u.PlatformAdmin {
		claims["cognito:groups"] = []string{"platform-admin"}
	}
	return jwt.Signed(s.signer).Claims(claims).Serialize()
}

func (s *Server) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                s.cfg.Issuer,
		"authorization_endpoint":                s.cfg.PublicURL + "/oauth2/authorize",
		"end_session_endpoint":                  s.cfg.PublicURL + "/logout",
		"token_endpoint":                        s.cfg.Issuer + "/oauth2/token",
		"jwks_uri":                              s.cfg.Issuer + "/.well-known/jwks.json",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
		"scopes_supported":                      []string{"openid", "email"},
	})
}

func (s *Server) jwks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: s.key.Public(), KeyID: keyID, Algorithm: string(jose.RS256), Use: "sig"},
	}})
}

var loginTemplate = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="zh-Hant"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>本機登入</title>
<style>
body{font:16px/1.6 system-ui;max-width:24rem;margin:12vh auto;padding:0 1rem;color:#222}
input[type=email]{width:100%;box-sizing:border-box;padding:.5rem;font:inherit}
button{margin-top:1rem;width:100%;padding:.6rem;font:inherit;background:#222;color:#fff;border:0;border-radius:.4rem}
p{color:#666;font-size:.9rem}
hr{margin:2rem 0;border:0;border-top:1px solid #ddd}
</style>
<h1>本機登入</h1>
<p>只在開發環境使用，代替 Cognito，不需要密碼。</p>
<form method="post">
<input type="hidden" name="email" value="{{.}}">
<button>以ABC熱炒的管理者登入</button>
<p>示範資料用 make seed 建立。</p>
</form>
<hr>
<form method="post">
<label>用其他 email 登入<input type="email" name="email" required autocomplete="off"></label>
<p>沒用過的 email 就是新註冊的人，可以開一個新品牌。</p>
<p><label><input type="checkbox" name="platform_admin" value="1"> 同時是平台管理者（查看與停用所有品牌，不能操作品牌裡的資料）</label></p>
<button>登入</button>
</form>`))

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if err := s.checkAuthorize(r.URL.Query()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = loginTemplate.Execute(w, DemoAdmin)
}

func (s *Server) checkAuthorize(q url.Values) error {
	switch {
	case q.Get("client_id") != s.cfg.ClientID:
		return fmt.Errorf("client_id 不正確")
	case !contains(s.cfg.RedirectURIs, q.Get("redirect_uri")):
		return fmt.Errorf("redirect_uri %q 不在允許的清單", q.Get("redirect_uri"))
	case q.Get("response_type") != "code":
		return fmt.Errorf("只支援 response_type=code")
	case q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256":
		return fmt.Errorf("一定要使用 PKCE（S256）")
	}
	return nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if err := s.checkAuthorize(q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.PostFormValue("email")))
	if !strings.Contains(email, "@") {
		http.Error(w, "email 格式不正確", http.StatusBadRequest)
		return
	}

	code := rand.Text()
	s.mu.Lock()
	s.codes[code] = grant{
		user:      User{Email: email, PlatformAdmin: r.PostFormValue("platform_admin") != ""},
		redirect:  q.Get("redirect_uri"),
		challenge: q.Get("code_challenge"),
		nonce:     q.Get("nonce"),
		expires:   time.Now().Add(codeTTL),
	}
	s.mu.Unlock()

	http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusSeeOther)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	if id != s.cfg.ClientID || secret != s.cfg.ClientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}

	var user User
	var nonce string
	issueRefresh := false
	s.mu.Lock()
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		code := r.PostFormValue("code")
		g, found := s.codes[code]
		delete(s.codes, code) // 授權碼只能用一次。
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		ok = found && time.Now().Before(g.expires) &&
			g.redirect == r.PostFormValue("redirect_uri") &&
			g.challenge == base64.RawURLEncoding.EncodeToString(sum[:])
		user, nonce, issueRefresh = g.user, g.nonce, true
	case "refresh_token":
		user, ok = s.refresh[r.PostFormValue("refresh_token")]
	default:
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}

	access, err := s.AccessToken(user)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	idToken, err := s.IDToken(user, nonce)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	body := map[string]any{
		"access_token": access, "id_token": idToken, "token_type": "Bearer", "expires_in": int(tokenTTL.Seconds()),
	}
	// 和 Cognito 一樣，用 refresh token 換新的 token 時不會再給新的 refresh token。
	if issueRefresh {
		token := rand.Text()
		s.mu.Lock()
		s.refresh[token] = user
		s.mu.Unlock()
		body["refresh_token"] = token
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("logout_uri")
	if !contains(s.cfg.LogoutURIs, target) {
		http.Error(w, "logout_uri 不在允許的清單", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
