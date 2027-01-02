// Command devidp 啟動只在本機使用的登入服務，代替 Cognito（見 internal/devidp）。
package main

import (
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
)

func main() {
	if err := run(); err != nil {
		slog.Error("devidp", "error", err)
		os.Exit(1)
	}
}

func run() error {
	server, err := devidp.New(devidp.Config{
		Issuer:       os.Getenv("OIDC_ISSUER"),
		PublicURL:    os.Getenv("PUBLIC_URL"),
		ClientID:     os.Getenv("OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		RedirectURIs: strings.Fields(os.Getenv("REDIRECT_URIS")),
		LogoutURIs:   strings.Fields(os.Getenv("LOGOUT_URIS")),
	})
	if err != nil {
		return err
	}
	slog.Info("devidp started", "url", os.Getenv("PUBLIC_URL"))
	srv := &http.Server{Addr: ":8090", Handler: server, ReadHeaderTimeout: 5 * time.Second}
	return srv.ListenAndServe()
}
