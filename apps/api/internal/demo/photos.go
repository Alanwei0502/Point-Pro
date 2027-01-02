package demo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
)

// Photos 代替 S3：照片直接存在資料夾裡。
type Photos struct {
	// Dir 是存放的資料夾，BaseURL 是網頁上看到的網址。
	Dir, BaseURL string
	// Cache 存放下載過的原始照片，重新產生時不用再下載一次。
	Cache string
}

var _ menu.Images = Photos{}

// uploadURL 是只有 RoundTrip 看得懂的上傳網址。
const uploadURL = "http://photos.invalid/"

// PresignUpload 實作 menu.Images。
func (p Photos) PresignUpload(_ context.Context, key, _ string, _ int64) (string, error) {
	return uploadURL + key, nil
}

// Delete 實作 menu.Images。示範不會刪除照片。
func (p Photos) Delete(context.Context, string) error { return nil }

// PublicURL 實作 menu.Images。
func (p Photos) PublicURL(key string) string { return p.BaseURL + "/" + key }

// RoundTrip 讓 devseed 的 http.Client 從 Cache 讀取照片，並把上傳的內容寫進 Dir。
func (p Photos) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPut {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, fmt.Errorf("讀取上傳的照片失敗：%w", err)
		}
		return respond(r, nil), write(p.Dir, strings.TrimPrefix(path.Clean(r.URL.Path), "/"), body)
	}
	name := path.Base(r.URL.Path)
	if body, err := read(p.Cache, name); err == nil {
		return respond(r, body), nil
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil || res.StatusCode != http.StatusOK {
		return res, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("下載照片失敗：%w", err)
	}
	return respond(r, body), write(p.Cache, name, body)
}

func respond(r *http.Request, body []byte) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body)), Request: r}
}

// read 與 write 用 os.Root 讀寫，檔名再奇怪也不會離開 dir。
func read(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(name)
}

func write(dir, name string, body []byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("建立照片的資料夾失敗：%w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("打開照片的資料夾失敗：%w", err)
	}
	defer func() { _ = root.Close() }()
	if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
		return fmt.Errorf("建立照片的資料夾失敗：%w", err)
	}
	if err := root.WriteFile(name, body, 0o600); err != nil {
		return fmt.Errorf("儲存照片失敗：%w", err)
	}
	return nil
}
