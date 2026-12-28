// Package objectstore 簽發上傳到 S3 的許可。
//
// 圖片由瀏覽器直接上傳到 S3，不經過 API：API 只產生限時、限定檔案類型與大小的網址。
// 簽章是純計算，這裡不會連線到 S3。
package objectstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// uploadExpiry 是上傳網址的有效時間，只需要夠瀏覽器送出一次請求。
const uploadExpiry = 5 * time.Minute

// Config 是 bucket 的設定。
type Config struct {
	Bucket string
	// PublicURL 是讀取圖片的網址開頭，正式環境是 CloudFront。
	PublicURL string
	// Endpoint 只有本機的模擬 S3 才需要；空字串代表真的 S3。
	Endpoint string
}

// Store 簽發上傳許可，並組出圖片的公開網址。
type Store struct {
	cfg     Config
	presign *s3.PresignClient
}

// New 建立 Store。awsCfg 提供區域與憑證，正式環境來自 EC2 的 IAM role。
func New(awsCfg aws.Config, cfg Config) *Store {
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		// 預設會替每次上傳加上 checksum，但簽章時還沒有檔案內容，算不出來。
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		if cfg.Endpoint != "" {
			o.BaseEndpoint = &cfg.Endpoint
			o.UsePathStyle = true // localhost 不能用 {bucket}.localhost。
		}
	})
	return &Store{cfg: cfg, presign: s3.NewPresignClient(client)}
}

// PresignUpload 產生上傳 key 的網址。檔案類型與大小都算在簽章裡，
// 實際上傳的內容和申請的不同時，S3 會拒絕。
func (s *Store) PresignUpload(ctx context.Context, key, contentType string, size int64) (string, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.cfg.Bucket, Key: &key, ContentType: &contentType, ContentLength: &size,
	}, s3.WithPresignExpires(uploadExpiry))
	if err != nil {
		return "", fmt.Errorf("產生上傳網址失敗：%w", err)
	}
	return req.URL, nil
}

// PublicURL 是圖片的公開網址。
func (s *Store) PublicURL(key string) string {
	return strings.TrimSuffix(s.cfg.PublicURL, "/") + "/" + key
}
