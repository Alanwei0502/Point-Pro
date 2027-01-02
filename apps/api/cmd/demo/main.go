// Command demo 建立公開示範的資料，並提供 API 給網頁伺服器輸出畫面（見 apps/web/demo/README.md）。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Alanwei0502/takotable/apps/api/internal/demo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	// 網頁要在建置時就知道時區，所以先單獨問一次，之後再用 TIME_ZONE 傳進來。
	if len(os.Args) > 1 && os.Args[1] == "zone" {
		fmt.Println(demo.DinnerZone(time.Now()))
		return nil
	}
	zone, err := time.LoadLocation(os.Getenv("TIME_ZONE"))
	if err != nil {
		return fmt.Errorf("TIME_ZONE 不正確：%w", err)
	}
	days := 60
	if raw := os.Getenv("DEMO_HISTORY_DAYS"); raw != "" {
		if days, err = strconv.Atoi(raw); err != nil {
			return fmt.Errorf("DEMO_HISTORY_DAYS 不正確：%w", err)
		}
	}
	admin, err := pgxpool.New(ctx, os.Getenv("MIGRATE_DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("MIGRATE_DATABASE_URL 不正確：%w", err)
	}
	defer admin.Close()
	app, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("DATABASE_URL 不正確：%w", err)
	}
	defer app.Close()

	photos := demo.Photos{Dir: os.Getenv("DEMO_PHOTOS"), Cache: os.Getenv("DEMO_PHOTO_CACHE"), BaseURL: os.Getenv("IMAGE_BASE_URL")}
	var client *http.Client
	if photos.Dir != "" {
		client = &http.Client{Transport: photos, Timeout: time.Minute}
	}
	d, err := demo.New(demo.Config{
		Admin: admin, App: app, Zone: zone, HistoryDays: days, SiteURL: url.URL{Scheme: "http", Host: "localhost"},
		Images: photos, HTTP: client,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
	})
	if err != nil {
		return err
	}
	defer d.Close()
	manifest, err := d.Seed(ctx)
	if err != nil {
		return err
	}
	// 先開始監聽才寫清單：輸出程式看到清單就可以連線。
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(os.Getenv("HOST"), os.Getenv("PORT")))
	if err != nil {
		return fmt.Errorf("API 無法啟動：%w", err)
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("轉換清單失敗：%w", err)
	}
	if err := os.WriteFile(os.Getenv("DEMO_MANIFEST"), raw, 0o600); err != nil {
		return fmt.Errorf("儲存清單失敗：%w", err)
	}
	return d.Serve(ctx, l)
}
