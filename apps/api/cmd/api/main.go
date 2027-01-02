// Command api 啟動章魚小二的 HTTP API。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // 正式環境的映像檔沒有時區資料庫，直接編進執行檔。

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/exaring/otelpgx"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Alanwei0502/takotable/apps/api/internal/account"
	"github.com/Alanwei0502/takotable/apps/api/internal/bill"
	"github.com/Alanwei0502/takotable/apps/api/internal/httpserver"
	"github.com/Alanwei0502/takotable/apps/api/internal/live"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/cognito"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/config"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/linepay"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/logging"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/mailer"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/objectstore"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/secretbox"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/stripe"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/telemetry"
	"github.com/Alanwei0502/takotable/apps/api/internal/reservation"
	"github.com/Alanwei0502/takotable/apps/api/internal/takeout"
)

// version 在建置時用 -ldflags "-X main.version=..." 注入，本機開發是 dev。
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("讀取設定失敗：%w", err)
	}

	logger := logging.New(cfg.Env == config.EnvProduction, cfg.LogLevel)
	slog.SetDefault(logger)

	if cfg.Env == config.EnvProduction {
		gin.SetMode(gin.ReleaseMode)
	}

	stopTelemetry, err := telemetry.Setup(context.Background(), version, cfg.ExportTraces, cfg.ExportMetrics)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := stopTelemetry(ctx); err != nil {
			logger.Error("telemetry shutdown failed", "error", err)
		}
	}()

	// 這時還不會真的連線，第一次查詢才連；資料庫比 API 晚啟動也沒關係。
	poolCfg, err := database.PoolConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("DATABASE_URL 不正確：%w", err)
	}
	// 每個查詢都會出現在 trace 裡。只記錄 SQL，不記錄參數（裡面有顧客的姓名與電話）。
	poolCfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithSpanNameFunc(database.QueryName))
	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		return fmt.Errorf("建立資料庫連線池失敗：%w", err)
	}
	defer pool.Close()
	if err := otelpgx.RecordStats(pool); err != nil {
		return fmt.Errorf("記錄資料庫連線池的指標失敗：%w", err)
	}

	// 區域與憑證來自環境變數或 EC2 的 IAM role。
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
	if err != nil {
		return fmt.Errorf("讀取 AWS 設定失敗：%w", err)
	}

	var mail reservation.Mailer = mailer.NewSES(awsCfg, cfg.MailFrom)
	if cfg.SMTPAddr != "" {
		mail = mailer.SMTP{Addr: cfg.SMTPAddr, From: cfg.MailFrom}
	}

	secrets, err := secretbox.New(cfg.SecretKey)
	if err != nil {
		return fmt.Errorf("SECRET_KEY 不正確：%w", err)
	}
	linePay := bill.NewLinePay(pool, linepay.New(cfg.LinePayURL), secrets, cfg.SiteURL, logger)

	hub := live.NewHub()
	router, err := httpserver.NewRouter(httpserver.Deps{
		Logger:   logger,
		Version:  version,
		DB:       pool,
		Verifier: auth.NewVerifier(cfg.OIDCIssuer, cfg.OIDCClientID),
		Images: objectstore.New(awsCfg, objectstore.Config{
			Bucket: cfg.ImageBucket, PublicURL: cfg.ImageBaseURL, Endpoint: cfg.S3Endpoint, InternalEndpoint: cfg.S3InternalEndpoint,
		}),
		Mailer:  mail,
		SiteURL: cfg.SiteURL,
		Live:    hub,
		LinePay: linePay,
		Stripe: stripe.New(stripe.Config{
			BaseURL: cfg.StripeURL, SecretKey: cfg.StripeSecretKey, WebhookSecret: cfg.StripeWebhookSecret, PriceID: cfg.StripePriceID,
		}),
	})
	if err != nil {
		return fmt.Errorf("建立 router 失敗：%w", err)
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		// 不設 WriteTimeout：即時更新的 SSE 是長連線，整體寫入時間不能有上限。
		IdleTimeout: 60 * time.Second,
	}

	// Shutdown 會等所有連線結束，所以要先讓 SSE 的長連線停下來。
	srv.RegisterOnShutdown(hub.Close)

	// 收到 Ctrl+C（SIGINT）或部署時的 SIGTERM 就開始優雅關閉。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go reservation.AnonymizeDaily(ctx, pool, logger)
	// 本機的登入服務沒有帳號資料，不需要刪除。
	if users, ok := cognito.PoolID(cfg.OIDCIssuer); ok {
		go account.RemoveLoginsDaily(ctx, pool, cognito.New(awsCfg, users), logger)
	}
	go hub.Listen(ctx, pool, logger)
	go linePay.SettleLoop(ctx)
	go takeout.PrintLoop(ctx, pool, logger)

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api started", "port", cfg.Port, "env", cfg.Env, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// 給進行中的請求最多 10 秒完成，再關閉。
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
