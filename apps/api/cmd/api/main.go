// Command api 啟動 Point Pro 的 HTTP API。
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

	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/httpserver"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/config"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/logging"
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

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           httpserver.NewRouter(httpserver.Deps{Logger: logger, Version: version}),
		ReadHeaderTimeout: 5 * time.Second,
		// 不設 WriteTimeout：之後的 SSE 是長連線，整體寫入時間不能有上限。
		IdleTimeout: 60 * time.Second,
	}

	// 收到 Ctrl+C（SIGINT）或部署時的 SIGTERM 就開始優雅關閉。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
