package devseed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database/dbtest"
)

type fakeImages struct{}

func (fakeImages) PresignUpload(_ context.Context, key, _ string, _ int64) (string, error) {
	return "http://s3.test/" + key, nil
}
func (fakeImages) Delete(context.Context, string) error { return nil }

func (fakeImages) PublicURL(key string) string { return key }

type roundTrip func(*http.Request) int

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: f(r), Body: io.NopCloser(strings.NewReader("jpeg")), Request: r}, nil
}

func TestRun(t *testing.T) {
	db := dbtest.New(t)
	var uploads atomic.Int32
	var broken atomic.Bool
	broken.Store(true)
	const admin = "0b3f1c1e-6f0a-4a57-9d8e-2f3f5a1c7d10"
	s := &Seeder{
		DB: db.App, Images: fakeImages{}, Log: slog.New(slog.DiscardHandler), AdminSubject: admin,
		// 晚上打烊後執行：今天已經沒有時段，訂位要從明天開始排。
		Now: func() time.Time {
			y, m, d := time.Now().UTC().Date()
			return time.Date(y, m, d+1, 15, 0, 0, 0, time.UTC)
		},
		HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) int {
			if r.Method == http.MethodPut {
				uploads.Add(1)
			} else if broken.Load() && strings.HasSuffix(r.URL.Path, "Auj0h27.jpeg") {
				return http.StatusTooManyRequests // 沙茶炒羊肉的照片第一次抓不到
			}
			return http.StatusOK
		})},
	}

	if err := s.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := uploads.Load(); got != 121 {
		t.Errorf("第一次上傳了 %d 張照片，應該是 121 張", got)
	}
	// 第二次只補上缺少的照片，其他資料不能重複建立。
	broken.Store(false)
	if err := s.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := uploads.Load(); got != 122 {
		t.Errorf("總共上傳了 %d 張照片，應該是 122 張", got)
	}

	var subject string
	if err := db.Admin.QueryRow(t.Context(), "SELECT cognito_sub FROM members WHERE cognito_sub IS NOT NULL").Scan(&subject); err != nil {
		t.Fatal(err)
	}
	if subject != admin {
		t.Errorf("管理者是 %s，應該是指定的 %s", subject, admin)
	}

	// 用擁有者查詢，確認真正寫進資料庫的數量。
	for query, want := range map[string]int{
		"SELECT count(*) FROM menu_categories":                    13,
		"SELECT count(*) FROM menu_items":                         123,
		"SELECT count(*) FROM menu_items WHERE image_key IS NULL": 0,
		"SELECT count(*) FROM option_groups WHERE name = '辣度'":    57,
		"SELECT count(*) FROM options WHERE price_delta > 0":      35,
		"SELECT price FROM menu_items WHERE name = '蛤蠣湯'":         100,
		"SELECT price_delta FROM options JOIN option_groups g ON g.id = option_group_id JOIN menu_items i ON i.id = menu_item_id WHERE i.name = '蛤蠣湯' AND options.name = '大'": 255,
		"SELECT count(*) FROM option_groups WHERE name = '份量'":    13,
		"SELECT count(*) FROM dining_tables":                      21,
		"SELECT count(*) FROM floor_fixtures":                     4,
		"SELECT count(*) FROM members WHERE pin_hash IS NOT NULL": 3,
		"SELECT count(*) FROM reservations":                       72,
		"SELECT count(DISTINCT reservation_id) FROM table_holds":  72,
	} {
		var got int
		if err := db.Admin.QueryRow(t.Context(), query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s：得到 %d，應該是 %d", query, got, want)
		}
	}
}

func TestRunLeavesNothingBehindOnFailure(t *testing.T) {
	db := dbtest.New(t)
	s := &Seeder{
		DB: db.App, Images: fakeImages{}, Log: slog.New(slog.DiscardHandler), AdminSubject: "admin",
		// 時段都已經過了，最後一步建立訂位會失敗。
		Now: func() time.Time { return time.Now().AddDate(0, -1, 0) },
	}
	if err := s.Run(t.Context()); err == nil {
		t.Fatal("建立訂位失敗時應該回報錯誤")
	}
	if _, err := s.brandID(t.Context()); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("失敗後不應該留下品牌：%v", err)
	}
}

// 資料庫不限制同名，重複的分類、餐點或選項要在這裡擋下來。
func TestSourceHasNoDuplicates(t *testing.T) {
	var d data
	if err := json.Unmarshal(source, &d); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	check := func(key string) {
		if seen[key] {
			t.Errorf("重複：%s", key)
		}
		seen[key] = true
	}
	for _, c := range d.Categories {
		check("分類 " + c.Name)
		for _, i := range c.Items {
			check("餐點 " + i.Name)
			for _, o := range i.Sizes {
				check("餐點 " + i.Name + " 的份量 " + o.Name)
			}
			for _, o := range i.Options {
				check("餐點 " + i.Name + " 的選項 " + o)
			}
		}
	}
}
