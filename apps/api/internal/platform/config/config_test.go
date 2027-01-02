package config

import (
	"log/slog"
	"testing"
)

// required 是沒有預設值、一定要設定的環境變數。
var required = map[string]string{
	"DATABASE_URL":   "postgres://localhost/test",
	"OIDC_ISSUER":    "http://localhost:8090",
	"OIDC_CLIENT_ID": "takotable",
	"IMAGE_BUCKET":   "images",
	"IMAGE_BASE_URL": "http://localhost:9090/images",
	"MAIL_FROM":      "no-reply@example.com",
	"SITE_URL":       "http://localhost",
	"LINE_PAY_URL":   "http://localhost:8091",
	"SECRET_KEY":     "test",

	"STRIPE_URL":            "http://localhost:8092",
	"STRIPE_SECRET_KEY":     "test",
	"STRIPE_WEBHOOK_SECRET": "test",
	"STRIPE_PRICE_ID":       "test",
}

// fakeEnv 以 required 為底，再用 m 覆蓋。
func fakeEnv(m map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		return required[k]
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(fakeEnv(nil))
	if err != nil {
		t.Fatalf("預設值不應該出錯：%v", err)
	}
	if cfg.Env != EnvDevelopment || cfg.Port != 8080 || cfg.LogLevel != slog.LevelInfo {
		t.Errorf("預設值不正確：%+v", cfg)
	}
}

func TestLoadFromEnv(t *testing.T) {
	cfg, err := load(fakeEnv(map[string]string{
		"APP_ENV":   "production",
		"PORT":      "9000",
		"LOG_LEVEL": "debug",
	}))
	if err != nil {
		t.Fatalf("不應該出錯：%v", err)
	}
	if cfg.Env != EnvProduction || cfg.Port != 9000 || cfg.LogLevel != slog.LevelDebug {
		t.Errorf("沒有讀到環境變數：%+v", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	cases := map[string]map[string]string{
		"未知的環境":      {"APP_ENV": "staging"},
		"PORT 不是數字":  {"PORT": "abc"},
		"PORT 超出範圍":  {"PORT": "70000"},
		"未知的 log 等級": {"LOG_LEVEL": "verbose"},
		"網址沒有協定":     {"SITE_URL": "takotable.example"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := load(fakeEnv(env)); err == nil {
				t.Error("應該要回傳錯誤")
			}
		})
	}
}

func TestLoadRequiresSettings(t *testing.T) {
	for name := range required {
		t.Run(name, func(t *testing.T) {
			if _, err := load(fakeEnv(map[string]string{name: ""})); err == nil {
				t.Errorf("沒有設定 %s 應該要失敗", name)
			}
		})
	}
}
