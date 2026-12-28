// Command devseed 在本機資料庫建立示範品牌「港都熱炒」，通常透過 make seed 執行。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devidp"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devseed"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/config"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/objectstore"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "devseed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("讀取設定失敗：%w", err)
	}
	// 示範帳號的 PIN 是公開的，不能放進正式環境。
	if cfg.Env != config.EnvDevelopment {
		return errors.New("只能在開發環境執行")
	}
	s3 := os.Getenv("SEED_S3_ENDPOINT")
	if s3 == "" {
		return errors.New("沒有設定 SEED_S3_ENDPOINT")
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("連線資料庫失敗：%w", err)
	}
	defer pool.Close()
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("讀取 AWS 設定失敗：%w", err)
	}

	seeder := devseed.Seeder{
		DB: pool,
		// 這裡從容器裡上傳，連不到給瀏覽器用的 localhost:9090。
		Images: objectstore.New(awsCfg, objectstore.Config{
			Bucket: cfg.ImageBucket, PublicURL: cfg.ImageBaseURL, Endpoint: s3,
		}),
		HTTP: &http.Client{Timeout: 30 * time.Second},
		Log:  slog.Default(),
		Now:  time.Now,
	}
	if err := seeder.Run(ctx); err != nil {
		return err
	}

	fmt.Printf("\n✅ 港都熱炒已就緒\n   後台　　 http://app.localhost（用 %s 登入）\n   顧客頁面 http://%s.localhost\n   門市裝置的員工編號與 PIN：\n", devidp.DemoAdmin, devseed.Brand)
	for _, p := range devseed.Staff {
		fmt.Printf("     %-7s 編號 %-4s PIN %s\n", p.Name, p.Number, p.PIN)
	}
	return nil
}
