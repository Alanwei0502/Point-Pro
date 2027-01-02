// Package config 從環境變數讀取 API 的設定。
//
// 設定一律來自環境變數（12-factor app），本機用 .env 或 docker compose 提供，
// 正式環境由部署流程從 SSM Parameter Store 注入。
package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
)

// Env 是執行環境。
type Env string

const (
	EnvDevelopment Env = "development"
	EnvProduction  Env = "production"
)

// Config 是 API 啟動時需要的全部設定。
type Config struct {
	Env      Env
	Port     int
	LogLevel slog.Level

	// DatabaseURL 以 takotable_app 角色連線，不能用資料表擁有者，否則 RLS 不會生效（ADR-0008）。
	DatabaseURL string
	// OIDCIssuer 與 OIDCClientID 用來驗證 access token。本機是 cmd/devidp，正式環境是 Cognito。
	OIDCIssuer   string
	OIDCClientID string

	// ImageBucket 存放餐點圖片，ImageBaseURL 是讀取圖片的網址開頭（正式環境是 CloudFront）。
	ImageBucket  string
	ImageBaseURL string
	// S3Endpoint 只有本機的模擬 S3 才需要。
	S3Endpoint string
	// S3InternalEndpoint 是本機的 API 在容器裡連到模擬 S3 的網址。
	S3InternalEndpoint string

	// SiteURL 是產品首頁的網址，寄給顧客的連結由它加上品牌子網域。
	SiteURL url.URL
	// MailFrom 是寄件人。有設定 SMTPAddr 就用 SMTP（本機的 Mailpit），否則用 Amazon SES。
	MailFrom string
	SMTPAddr string

	// LinePayURL 是 LINE Pay API 的網址，正式、sandbox 與本機的模擬服務不同。
	LinePayURL string
	// SecretKey 用來加密存進資料庫的密鑰，32 bytes 的 base64。遺失的話所有門市都要重新設定 LINE Pay。
	SecretKey string

	// Stripe 處理品牌的訂閱。StripeURL 是 https://api.stripe.com 或本機的模擬服務，
	// StripeWebhookSecret 用來確認通知真的來自 Stripe，StripePriceID 是付費方案的價格。
	StripeURL           string
	StripeSecretKey     string
	StripeWebhookSecret string
	StripePriceID       string

	// ExportTraces、ExportMetrics 代表有設定接收 trace 與指標的服務。
	// 網址由 OpenTelemetry 套件自己讀取 OTEL_EXPORTER_OTLP_{TRACES,METRICS}_ENDPOINT。
	ExportTraces, ExportMetrics bool
}

// Load 讀取環境變數並驗證；任何一項不合法就回傳錯誤，讓程式在啟動時就失敗，
// 而不是帶著錯誤的設定跑起來。
func Load() (Config, error) {
	return load(os.Getenv)
}

// load 接收一個讀取環境變數的函式，方便測試時注入假的值。
func load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Env:      Env(withDefault(getenv("APP_ENV"), string(EnvDevelopment))),
		Port:     8080,
		LogLevel: slog.LevelInfo,
	}

	switch cfg.Env {
	case EnvDevelopment, EnvProduction:
	default:
		return Config{}, fmt.Errorf("APP_ENV 必須是 development 或 production，收到 %q", cfg.Env)
	}

	if v := getenv("PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("PORT 必須是 1–65535 的整數，收到 %q", v)
		}
		cfg.Port = port
	}

	if v := getenv("LOG_LEVEL"); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return Config{}, fmt.Errorf("LOG_LEVEL 必須是 debug、info、warn 或 error，收到 %q", v)
		}
	}

	for name, target := range map[string]*string{
		"DATABASE_URL":   &cfg.DatabaseURL,
		"OIDC_ISSUER":    &cfg.OIDCIssuer,
		"OIDC_CLIENT_ID": &cfg.OIDCClientID,
		"IMAGE_BUCKET":   &cfg.ImageBucket,
		"IMAGE_BASE_URL": &cfg.ImageBaseURL,
		"MAIL_FROM":      &cfg.MailFrom,
		"LINE_PAY_URL":   &cfg.LinePayURL,
		"SECRET_KEY":     &cfg.SecretKey,

		"STRIPE_URL":            &cfg.StripeURL,
		"STRIPE_SECRET_KEY":     &cfg.StripeSecretKey,
		"STRIPE_WEBHOOK_SECRET": &cfg.StripeWebhookSecret,
		"STRIPE_PRICE_ID":       &cfg.StripePriceID,
	} {
		if *target = getenv(name); *target == "" {
			return Config{}, fmt.Errorf("沒有設定 %s", name)
		}
	}

	cfg.S3Endpoint = getenv("S3_ENDPOINT")
	cfg.S3InternalEndpoint = getenv("S3_INTERNAL_ENDPOINT")
	cfg.SMTPAddr = getenv("SMTP_ADDR")
	cfg.ExportTraces = getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != ""
	cfg.ExportMetrics = getenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT") != ""

	site, err := url.Parse(getenv("SITE_URL"))
	if err != nil || site.Host == "" || (site.Scheme != "http" && site.Scheme != "https") {
		return Config{}, fmt.Errorf("SITE_URL 必須是完整的網址，收到 %q", getenv("SITE_URL"))
	}
	cfg.SiteURL = *site

	return cfg, nil
}

func withDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
