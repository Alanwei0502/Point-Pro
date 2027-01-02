package export

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/sheet"
)

const batch = 7 * 24 * time.Hour

type location struct {
	dbgen.Location
	zone *time.Location
}

func (l location) minute(t time.Time) string { return t.In(l.zone).Format("2006-01-02 15:04") }

func (l location) minuteOrEmpty(t *time.Time) string {
	if t == nil {
		return ""
	}
	return l.minute(*t)
}

type source struct {
	tx        pgx.Tx
	q         *dbgen.Queries
	images    menu.Images
	locations []location
	byID      map[uuid.UUID]location
	first     time.Time
	last      time.Time
	zone      *time.Location
}

func (s *source) eachBatch(fn func(from, until time.Time) error) error {
	for from := s.first; !from.After(s.last); from = from.Add(batch) {
		if err := fn(from, from.Add(batch)); err != nil {
			return err
		}
	}
	return nil
}

func (s *source) eachLocationBatch(fn func(l location, from, until time.Time) error) error {
	for _, l := range s.locations {
		if err := s.eachBatch(func(from, until time.Time) error { return fn(l, from, until) }); err != nil {
			return err
		}
	}
	return nil
}

type file struct {
	name, about string
	header      []string
	write       func(ctx context.Context, s *source, w *csv.Writer) error
}

func writeArchive(ctx context.Context, tx pgx.Tx, out *response, images menu.Images, brandName string) error {
	s, err := newSource(ctx, tx, images)
	if err != nil {
		return err
	}
	now := time.Now().In(s.zone)
	archive := zip.NewWriter(out)
	create := func(name string) (io.Writer, error) {
		return archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
	}
	send := func() error {
		if err := archive.Flush(); err != nil {
			return err
		}
		return out.flush()
	}

	readme, err := create("說明.txt")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(readme, describe(brandName, now)); err != nil {
		return err
	}
	if err := send(); err != nil {
		return err
	}
	for _, f := range files {
		entry, err := create(f.name)
		if err != nil {
			return err
		}
		w, err := sheet.NewWriter(entry, f.header...)
		if err != nil {
			return err
		}
		if err := f.write(ctx, s, w); err != nil {
			return fmt.Errorf("匯出%s失敗：%w", f.name, err)
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return err
		}
		if err := send(); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return out.flush()
}

func newSource(ctx context.Context, tx pgx.Tx, images menu.Images) (*source, error) {
	s := &source{tx: tx, q: dbgen.New(tx), images: images, byID: map[uuid.UUID]location{}, zone: time.UTC}
	rows, err := s.q.ListLocations(ctx)
	if err != nil {
		return nil, fmt.Errorf("查詢門市失敗：%w", err)
	}
	for _, r := range rows {
		zone, err := time.LoadLocation(r.Timezone)
		if err != nil {
			return nil, fmt.Errorf("門市 %s 的時區不正確：%w", r.ID, err)
		}
		l := location{Location: r, zone: zone}
		s.locations = append(s.locations, l)
		s.byID[r.ID] = l
	}
	if len(s.locations) > 0 {
		s.zone = s.locations[0].zone
	}
	period, err := s.q.GetExportPeriod(ctx)
	if err != nil {
		return nil, fmt.Errorf("查詢資料的期間失敗：%w", err)
	}
	s.first, s.last = period.FirstAt, period.LastAt
	return s, nil
}

func describe(brandName string, now time.Time) string {
	lines := []string{
		brandName + "的全部資料",
		"下載時間：" + now.Format("2006-01-02 15:04 MST"),
		"",
		"檔案",
	}
	for _, f := range files {
		lines = append(lines, "- "+f.name+"："+f.about)
	}
	lines = append(lines,
		"",
		"怎麼看",
		"- 所有檔案都是同一個時間點的資料，包含每一家門市，可以用 Excel 開啟。",
		"- 對照編號相同的帳單、訂單、線上付款與訂位，是同一組客人或同一張外帶。",
		"- 時間是門市當地的時間；操作紀錄和這份說明用第一家門市的時區。金額是新台幣。",
		"- 開頭多一個 ' 的內容，是為了不讓試算表把它當成公式、日期或數字，例如電話的第一個 0。",
		"- 顧客的資料是空白，代表已經滿 12 個月自動清除，或依顧客的要求刪除。",
		"",
		"不包含",
		"- PIN、裝置的憑證、LINE Pay 的密鑰，以及顧客查看訂位與訂單的連結。",
		"- 菜單的圖片檔，只有網址，需要時請自行下載。",
		"",
		"請注意：檔案裡有顧客與店員的個人資料，請妥善保管，用完就刪除。",
	)
	return sheet.BOM + strings.Join(lines, "\r\n") + "\r\n"
}
