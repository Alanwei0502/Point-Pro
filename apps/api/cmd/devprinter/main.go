// Command devprinter 啟動只在本機使用的模擬出單機（見 internal/devprinter）。
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/devprinter"
)

func main() {
	web := devprinter.NewWeb(os.Getenv("API_URL"))
	go web.Run(context.Background())
	srv := &http.Server{Addr: ":8093", Handler: web, ReadHeaderTimeout: 5 * time.Second}
	slog.Info("devprinter started", "api", os.Getenv("API_URL"))
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("devprinter", "error", err)
		os.Exit(1)
	}
}
