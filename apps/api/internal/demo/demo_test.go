package demo

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database/dbtest"
)

func TestDinnerZone(t *testing.T) {
	// 不管什麼時候產生，門市都是晚上 7 點多，而且時區真的存在。
	for hour := range 24 {
		now := time.Date(2027, 1, 2, hour, 59, 0, 0, time.UTC)
		zone, err := time.LoadLocation(DinnerZone(now))
		if err != nil {
			t.Fatal(err)
		}
		if got := now.In(zone).Hour(); got != dinner {
			t.Errorf("UTC %d 點時門市是 %d 點", hour, got)
		}
	}
}

func seed(t *testing.T, db *dbtest.DB, zone string, client *http.Client, photos Photos) (*Demo, Manifest, error) {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	d, err := New(Config{
		Admin: db.Admin, App: db.AppPool(t, 10), Zone: loc, HistoryDays: 2, SiteURL: url.URL{Scheme: "http", Host: "localhost"},
		Images: photos, HTTP: client, Log: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	m, err := d.Seed(t.Context())
	return d, m, err
}

func TestSeed(t *testing.T) {
	db := dbtest.New(t)
	// 每張照片都已經下載過，測試不連到外部網站。
	photos := Photos{Dir: t.TempDir(), Cache: t.TempDir(), BaseURL: "/photos"}
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return respond(r, []byte("jpeg")), nil
		}
		return photos.RoundTrip(r)
	})}

	d, m, err := seed(t, db, DinnerZone(time.Now()), client, photos)
	if err != nil {
		t.Fatal(err)
	}

	for key, target := range m.Pages {
		if site, path, ok := strings.Cut(target, ":"); !ok || (site != "app" && site != "shop") || !strings.HasPrefix(path, "/") || strings.HasSuffix(path, "/") {
			t.Errorf("%s 的頁面不正確：%s", key, target)
		}
	}

	// 每一種狀態都要看得到。
	for what, c := range map[string]struct {
		query string
		want  []string
	}{
		"訂位":       {"SELECT DISTINCT status::text FROM reservations", []string{"cancelled", "confirmed", "no_show", "seated"}},
		"LINE Pay": {"SELECT DISTINCT status::text FROM line_payments", []string{"confirming", "paid", "pending", "refunded"}},
		"付款方式":     {"SELECT DISTINCT method::text FROM bills", []string{"card", "cash", "line_pay", "other"}},
	} {
		rows, err := db.Admin.Query(t.Context(), c.query)
		if err != nil {
			t.Fatalf("%s：%v", what, err)
		}
		var got []string
		for rows.Next() {
			var status string
			if err := rows.Scan(&status); err != nil {
				t.Fatal(err)
			}
			got = append(got, status)
		}
		for _, want := range c.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s 沒有 %s：%v", what, want, got)
			}
		}
	}

	var cancelled int
	if err := db.Admin.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action IN ('takeout_cancelled', 'menu_item_price_changed')").Scan(&cancelled); err != nil {
		t.Fatal(err)
	}
	if cancelled != 2 {
		t.Errorf("店家取消外帶與餐點漲價的紀錄有 %d 筆", cancelled)
	}

	// 示範會公開，電話不能是真的有人在用的。
	var phones []string
	if err := db.Admin.QueryRow(t.Context(), `SELECT coalesce(array_agg(phone), '{}') FROM (
		SELECT guest_phone AS phone FROM reservations UNION SELECT phone FROM online_takeouts) p WHERE phone <> '' AND phone NOT LIKE '0900-000-%'`).Scan(&phones); err != nil {
		t.Fatal(err)
	}
	if len(phones) > 0 {
		t.Errorf("電話不是示範用的號碼：%v", phones)
	}

	// 輸出程式用清單裡的憑證讀取畫面。
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/brands/abc", nil)
	r.Header.Set("Authorization", "Bearer "+m.Token)
	w := httptest.NewRecorder()
	d.Handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "zuoying") {
		t.Errorf("後台的憑證不能用：%d %s", w.Code, w.Body)
	}
}

func TestSeedStops(t *testing.T) {
	db := dbtest.New(t)
	photos := Photos{Dir: t.TempDir(), Cache: t.TempDir()}
	var tries int
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "Auj0h27.jpeg") {
			tries++
			return nil, errors.New("連不上")
		}
		if r.Method == http.MethodGet {
			return respond(r, nil), nil
		}
		return photos.RoundTrip(r)
	})}

	// 兩項都要在開始建立營業紀錄之前就停下來。
	if _, _, err := seed(t, db, "Etc/GMT"+map[bool]string{true: "+6", false: "-6"}[time.Now().UTC().Hour() > 6], client, photos); err == nil {
		t.Error("不是晚餐時間也建立了")
	}
	if _, _, err := seed(t, db, DinnerZone(time.Now()), client, photos); err == nil || !strings.Contains(err.Error(), "照片") || tries != 3 {
		t.Errorf("少了照片也建立了（試了 %d 次）：%v", tries, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPhotos(t *testing.T) {
	var hits int
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/missing.jpeg" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, "photo")
	}))
	defer origin.Close()
	p := Photos{Dir: t.TempDir(), Cache: t.TempDir(), BaseURL: "/demo/photos"}
	client := http.Client{Transport: p}
	// twice 抓兩次，回傳兩次的狀態。
	var get func(path string) int
	twice := func(path string) [2]int { return [2]int{get(path), get(path)} }
	get = func(path string) int {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, origin.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		return res.StatusCode
	}

	// 下載過的不用再下載；失敗的不能存起來，下次才會再試。
	if got := twice("/a.jpeg"); got != [2]int{http.StatusOK, http.StatusOK} || hits != 1 {
		t.Errorf("同一張照片下載了 %d 次", hits)
	}
	if got := twice("/missing.jpeg"); got != [2]int{http.StatusTooManyRequests, http.StatusTooManyRequests} || hits != 3 {
		t.Errorf("失敗的照片沒有再試：%d", hits)
	}

	target, err := p.PresignUpload(t.Context(), "abc/a.jpg", "image/jpeg", 5)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPut, target, strings.NewReader("photo"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if got, err := os.ReadFile(filepath.Join(p.Dir, "abc", "a.jpg")); err != nil || string(got) != "photo" {
		t.Errorf("照片沒有存到資料夾：%q %v", got, err)
	}
	if got := p.PublicURL("abc/a.jpg"); got != "/demo/photos/abc/a.jpg" {
		t.Errorf("照片的網址是 %s", got)
	}
}
