package objectstore

import (
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

func TestPresignUpload(t *testing.T) {
	store := New(aws.Config{
		Region:      "ap-east-2",
		Credentials: credentials.NewStaticCredentialsProvider("id", "secret", ""),
	}, Config{Bucket: "images", PublicURL: "https://img.example.com/", Endpoint: "http://localhost:9090"})

	raw, err := store.PresignUpload(t.Context(), "brands/a/menu/1.png", "image/png", 1234)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "localhost:9090" || u.Path != "/images/brands/a/menu/1.png" {
		t.Errorf("網址不正確：%s", raw)
	}
	// 類型與大小沒有算進簽章的話，拿到網址的人就能上傳任意檔案。
	signed := strings.Split(u.Query().Get("X-Amz-SignedHeaders"), ";")
	for _, want := range []string{"content-length", "content-type", "host"} {
		found := false
		for _, h := range signed {
			found = found || h == want
		}
		if !found {
			t.Errorf("簽章沒有包含 %s：%v", want, signed)
		}
	}
	if u.Query().Get("X-Amz-Expires") != "300" {
		t.Errorf("有效時間不正確：%s", u.Query().Get("X-Amz-Expires"))
	}
	if got := store.PublicURL("a.png"); got != "https://img.example.com/a.png" {
		t.Errorf("公開網址不正確：%s", got)
	}
}
