// Command devseed 建立示範品牌「ABC熱炒」。本機用 make seed，QA 用 make infra-seed 執行。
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

	"github.com/Alanwei0502/takotable/apps/api/internal/devidp"
	"github.com/Alanwei0502/takotable/apps/api/internal/devseed"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/config"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/objectstore"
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
	opts, err := loadOptions(cfg.Env, os.Getenv)
	if err != nil {
		return err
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
		Images: objectstore.New(awsCfg, objectstore.Config{
			Bucket: cfg.ImageBucket, PublicURL: cfg.ImageBaseURL, Endpoint: opts.s3Endpoint,
		}),
		HTTP: &http.Client{Timeout: 30 * time.Second},
		Log:  slog.Default(),
		Now:  time.Now,

		AdminSubject: opts.adminSubject,
	}
	if err := seeder.Run(ctx); err != nil {
		return err
	}

	site := cfg.SiteURL
	fmt.Printf("\n✅ ABC熱炒已就緒\n   後台　　 %s://app.%s（用 %s 登入）\n   顧客頁面 %s://%s.%s\n   門市裝置的員工編號與 PIN：\n",
		site.Scheme, site.Host, opts.adminName, site.Scheme, devseed.Brand, site.Host)
	for _, p := range devseed.Staff {
		fmt.Printf("     %-7s 編號 %-4s PIN %s\n", p.Name, p.Number, p.PIN)
	}
	return nil
}

type options struct {
	// s3Endpoint 只有本機的模擬 S3 才需要；空字串代表真的 S3。
	s3Endpoint string
	// adminSubject 是示範品牌管理者的登入帳號，adminName 是印給人看的說明。
	adminSubject, adminName string
}

// loadOptions 決定可不可以執行，以及由誰當管理者。示範帳號的 PIN 是公開的，不能放進 prod：
// 除了本機，只有明確設定 ALLOW_SEED 的環境可以執行，Terraform 只替 QA 設定（infra/modules/app/settings.tf）。
func loadOptions(env config.Env, getenv func(string) string) (options, error) {
	if env == config.EnvDevelopment {
		// 這裡從容器裡上傳，連不到給瀏覽器用的 localhost:9090。
		s3 := getenv("SEED_S3_ENDPOINT")
		if s3 == "" {
			return options{}, errors.New("沒有設定 SEED_S3_ENDPOINT")
		}
		admin := devidp.User{Email: devidp.DemoAdmin}
		return options{s3Endpoint: s3, adminSubject: admin.Subject(), adminName: admin.Email}, nil
	}
	if getenv("ALLOW_SEED") != "true" {
		return options{}, errors.New("這個環境不能建立示範資料")
	}
	subject := getenv("SEED_ADMIN_SUBJECT")
	if subject == "" {
		return options{}, errors.New("沒有設定 SEED_ADMIN_SUBJECT")
	}
	return options{adminSubject: subject, adminName: "執行時指定的帳號"}, nil
}
