// Command devlinepay 啟動只在本機使用的模擬 LINE Pay（見 internal/devlinepay）。
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/devlinepay"
)

func main() {
	srv := &http.Server{
		Addr: ":8091", Handler: devlinepay.New(os.Getenv("PUBLIC_URL")), ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("devlinepay started", "url", os.Getenv("PUBLIC_URL"))
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("devlinepay", "error", err)
		os.Exit(1)
	}
}
