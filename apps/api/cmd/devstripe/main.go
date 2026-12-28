// Command devstripe 啟動只在本機使用的模擬 Stripe（見 internal/devstripe）。
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devstripe"
)

func main() {
	srv := &http.Server{
		Addr: ":8092", Handler: devstripe.New(os.Getenv("PUBLIC_URL"), os.Getenv("WEBHOOK_URL")), ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("devstripe started", "url", os.Getenv("PUBLIC_URL"))
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("devstripe", "error", err)
		os.Exit(1)
	}
}
