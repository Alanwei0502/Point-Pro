// Package devseed 建立本機用的示範品牌「港都熱炒」，資料來自舊版 Point Pro。
//
// 資料都經過 API 真正的 handler 寫入，不自己寫 INSERT：桌位分配、代稱與 PIN 的檢查都沿用同一份程式，
// 不會出現實際操作不出來的資料。只在開發環境使用，正式環境的映像檔不會包含這個 package。
package devseed

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/brand"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/devidp"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/member"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/menu"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/auth"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/mailer"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/reservation"
)

// 示範品牌與門市的網址代稱。
const (
	Brand    = "gangdu"
	Location = "zhongshan"
)

// 訂位分散在今天起的幾天內。
const reservationDays = 7

// Staff 是可以在門市裝置上操作的人。PIN 只用在本機的示範資料。
var Staff = []struct{ Name, Number, PIN string }{
	{"admin", "1", "258036"}, // 管理者，也用來核准作廢帳單
	{"staff1", "101", "147025"},
	{"staff2", "102", "369014"},
}

//go:embed gangdu.json
var source []byte

type data struct {
	Categories []struct {
		Name  string
		Items []item
	}
	Guests []guest
}

type item struct {
	Name, Description, Photo string
	Price                    int
	// Sizes 是分大、中、小的餐點每一種份量的價格，由小到大。有 Sizes 就不用 Price。
	Sizes []struct {
		Name  string
		Price int
	}
	Options []string
}

type guest struct {
	Name, Phone, Note string
	People            int
}

// Seeder 建立示範資料。
type Seeder struct {
	DB database.Beginner
	// Images 簽發上傳網址，HTTP 要連得到它。
	Images menu.Images
	// HTTP 用來下載餐點照片，並上傳到 Images。
	HTTP *http.Client
	Log  *slog.Logger
	Now  func() time.Time
}

// Run 建立示範品牌。已經建立過就不動原有的資料，只補上缺少的照片，
// 並在接下來幾天都沒有訂位時補上訂位。
func (s *Seeder) Run(ctx context.Context) error {
	var d data
	if err := json.Unmarshal(source, &d); err != nil {
		return fmt.Errorf("讀取 gangdu.json 失敗：%w", err)
	}
	ctx = auth.WithIdentity(ctx, auth.Identity{Subject: devidp.User{Email: devidp.DemoAdmin}.Subject()})

	_, err := s.brandID(ctx)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// 全部在同一個交易裡（handler 開的交易會變成 savepoint），中途失敗不會留下一半的資料。
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if exists {
			s.Log.Info("港都熱炒已經存在，保留原有的資料")
		} else {
			if err := s.createBrand(ctx, tx); err != nil {
				return err
			}
			if err := s.createMenu(ctx, tx, d); err != nil {
				return err
			}
		}
		return s.createReservations(ctx, tx, d.Guests)
	})
	if err != nil {
		return err
	}
	return s.addPhotos(ctx, d)
}

func (s *Seeder) brandID(ctx context.Context) (id uuid.UUID, err error) {
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		b, err := dbgen.New(tx).FindPublicBrand(ctx, Brand)
		id = b.ID
		return err
	})
	if err != nil {
		return id, fmt.Errorf("查詢示範品牌失敗：%w", err)
	}
	return id, nil
}

// createBrand 建立品牌、門市、營業時間、桌位與成員。
func (s *Seeder) createBrand(ctx context.Context, tx pgx.Tx) error {
	if _, err := brand.NewHandler(tx).CreateBrand(ctx, apigen.CreateBrandRequestObject{Body: &apigen.NewBrand{
		Slug: Brand, Name: "港都熱炒", DisplayName: Staff[0].Name,
		Location: apigen.Location{Slug: Location, Name: "中山旗艦店"},
	}}); err != nil {
		return fmt.Errorf("建立品牌失敗：%w", err)
	}

	r := s.reservations(tx)
	var hours []apigen.OpeningHours
	for weekday := range 7 {
		hours = append(hours, apigen.OpeningHours{Weekday: weekday, OpensAt: "17:30", ClosesAt: "23:30"})
	}
	if _, err := r.UpdateBookingRules(ctx, apigen.UpdateBookingRulesRequestObject{
		Brand: Brand, Location: Location,
		Body: &apigen.UpdateBookingRulesJSONRequestBody{SlotMinutes: 30, DiningMinutes: 120, BookingDays: 30, Hours: hours},
	}); err != nil {
		return fmt.Errorf("設定營業時間失敗：%w", err)
	}
	plan := apigen.FloorPlanInput{Plan: apigen.FloorPlan{Columns: 24, Rows: 14, Fixtures: []apigen.FloorFixture{
		{Label: "廚房", X: 0, Y: 0, Width: 10, Height: 2},
		{Label: "櫃檯", X: 10, Y: 0, Width: 6, Height: 2},
		{Label: "洗手間", X: 20, Y: 0, Width: 4, Height: 2},
		{Label: "門口", X: 10, Y: 13, Width: 3, Height: 1},
	}}}
	for _, area := range []struct {
		name     string
		capacity int
		size     int
		shape    apigen.TablePlacementShape
		at       [][2]int // 每張桌子左上角的格子
	}{
		{"A", 2, 2, apigen.ShapeRectangle, [][2]int{{1, 3}, {4, 3}, {7, 3}, {1, 6}, {4, 6}, {7, 6}}},
		{"B", 2, 2, apigen.ShapeRectangle, [][2]int{{11, 3}, {14, 3}, {17, 3}, {11, 6}, {14, 6}, {17, 6}}},
		{"C", 2, 2, apigen.ShapeRectangle, [][2]int{{1, 10}, {4, 10}, {7, 10}, {11, 10}, {14, 10}, {17, 10}}},
		{"G", 10, 3, apigen.ShapeRound, [][2]int{{20, 3}, {20, 7}, {20, 11}}},
	} {
		for n, at := range area.at {
			res, err := r.CreateTable(ctx, apigen.CreateTableRequestObject{
				Brand: Brand, Location: Location,
				Body: &apigen.TableInput{Name: fmt.Sprintf("%s%d", area.name, n+1), Capacity: area.capacity},
			})
			if err != nil {
				return fmt.Errorf("建立桌位失敗：%w", err)
			}
			plan.Tables = append(plan.Tables, struct {
				Id        uuid.UUID             `json:"id"`
				Placement apigen.TablePlacement `json:"placement"`
			}{res.(apigen.CreateTable201JSONResponse).Id, apigen.TablePlacement{
				X: at[0], Y: at[1], Width: area.size, Height: area.size, Shape: area.shape,
			}})
		}
	}
	if _, err := r.UpdateFloorPlan(ctx, apigen.UpdateFloorPlanRequestObject{Brand: Brand, Location: Location, Body: &plan}); err != nil {
		return fmt.Errorf("擺放座位圖失敗：%w", err)
	}

	m := member.NewHandler(tx)
	if _, err := m.SetMyPin(ctx, apigen.SetMyPinRequestObject{
		Brand: Brand, Body: &apigen.PinCredential{EmployeeNumber: Staff[0].Number, Pin: Staff[0].PIN},
	}); err != nil {
		return fmt.Errorf("設定管理者的 PIN 失敗：%w", err)
	}
	for _, p := range Staff[1:] {
		if _, err := m.CreateStaff(ctx, apigen.CreateStaffRequestObject{
			Brand: Brand, Location: Location,
			Body: &apigen.NewStaff{DisplayName: p.Name, EmployeeNumber: p.Number, Pin: p.PIN},
		}); err != nil {
			return fmt.Errorf("建立店員失敗：%w", err)
		}
	}
	return nil
}

func (s *Seeder) createMenu(ctx context.Context, tx pgx.Tx, d data) error {
	h := menu.NewHandler(tx, s.Images)
	for _, c := range d.Categories {
		res, err := h.CreateMenuCategory(ctx, apigen.CreateMenuCategoryRequestObject{
			Brand: Brand, Body: &apigen.CreateMenuCategoryJSONRequestBody{Name: c.Name},
		})
		if err != nil {
			return fmt.Errorf("建立分類 %s 失敗：%w", c.Name, err)
		}
		category := res.(apigen.CreateMenuCategory201JSONResponse).Id

		for _, i := range c.Items {
			if _, err := h.CreateMenuItem(ctx, apigen.CreateMenuItemRequestObject{
				Brand: Brand, Body: i.input(category),
			}); err != nil {
				return fmt.Errorf("建立餐點 %s 失敗：%w", i.Name, err)
			}
		}
	}
	return nil
}

// optionGroups 是舊版的三種客製選項。每道餐點只有其中一部分。
var optionGroups = []struct {
	name     string
	min, max int // max 是 0 代表可以全選
	prices   map[string]int
}{
	{"辣度", 1, 1, map[string]int{"不辣": 0, "小辣": 0, "中辣": 0, "大辣": 0}},
	{"特別調整", 0, 0, map[string]int{
		"少油": 0, "少鹽": 0, "無味素": 0, "不加蔥": 0, "不加洋蔥": 0, "不加香菜": 0, "吃素": 0, "蛋奶素": 0,
	}},
	{"加量", 0, 1, map[string]int{"加量10元": 10, "加量20元": 20}},
}

func (i item) input(category openapi_types.UUID) *apigen.MenuItemInput {
	in := &apigen.MenuItemInput{
		CategoryId: category, Name: i.Name, Description: i.Description, Price: i.Price,
		OptionGroups: []apigen.MenuOptionGroupInput{},
	}
	if len(i.Sizes) > 0 {
		// 選項只能加價，所以餐點的價格是最小份，其他份量再補差額。
		in.Price = i.Sizes[0].Price
		sizes := apigen.MenuOptionGroupInput{Name: "份量", MinSelect: 1, MaxSelect: 1}
		for _, size := range i.Sizes {
			sizes.Options = append(sizes.Options, apigen.MenuOptionInput{Name: size.Name, PriceDelta: size.Price - in.Price})
		}
		in.OptionGroups = append(in.OptionGroups, sizes)
	}
	for _, g := range optionGroups {
		var options []apigen.MenuOptionInput
		for _, name := range i.Options {
			if price, ok := g.prices[name]; ok {
				options = append(options, apigen.MenuOptionInput{Name: name, PriceDelta: price})
			}
		}
		if len(options) == 0 {
			continue
		}
		limit := g.max
		if limit == 0 {
			limit = len(options)
		}
		in.OptionGroups = append(in.OptionGroups, apigen.MenuOptionGroupInput{
			Name: g.name, MinSelect: g.min, MaxSelect: limit, Options: options,
		})
	}
	return in
}

// createReservations 把客人依序排進接下來幾天的時段；客滿就往後一個時段找。
func (s *Seeder) createReservations(ctx context.Context, tx pgx.Tx, guests []guest) error {
	h := s.reservations(tx)
	slots, booked, err := s.openSlots(ctx, h)
	if err != nil || booked {
		return err
	}
	for i, g := range guests {
		placed := false
		for n := range slots {
			_, err := h.CreateReservation(ctx, apigen.CreateReservationRequestObject{
				Brand: Brand, Location: Location,
				Body: &apigen.StaffReservationInput{
					StartsAt: slots[(i+n)%len(slots)], PartySize: g.People, Name: g.Name, Phone: g.Phone, Note: g.Note,
				},
			})
			var apiErr *apierr.Error
			if errors.As(err, &apiErr) && apiErr.Code == "slot_full" {
				continue
			}
			if err != nil {
				return fmt.Errorf("建立 %s 的訂位失敗：%w", g.Name, err)
			}
			placed = true
			break
		}
		if !placed {
			return fmt.Errorf("%s 的訂位排不進任何時段", g.Name)
		}
	}
	s.Log.Info("建立訂位", "count", len(guests))
	return nil
}

// openSlots 列出接下來幾天還可以訂的時段，並回報這幾天是否已經有訂位。
func (s *Seeder) openSlots(ctx context.Context, h *reservation.Handler) (slots []time.Time, booked bool, err error) {
	now := s.Now()
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		return nil, false, fmt.Errorf("讀取時區失敗：%w", err)
	}
	y, m, d := now.In(taipei).Date()
	for n := range reservationDays {
		date := openapi_types.Date{Time: time.Date(y, m, d+n, 0, 0, 0, 0, time.UTC)}
		res, err := h.ListReservations(ctx, apigen.ListReservationsRequestObject{
			Brand: Brand, Location: Location, Params: apigen.ListReservationsParams{Date: &date},
		})
		if err != nil {
			return nil, false, fmt.Errorf("查詢訂位失敗：%w", err)
		}
		if len(res.(apigen.ListReservations200JSONResponse).Reservations) > 0 {
			return nil, true, nil
		}
		for half := range 9 { // 17:30 到 21:30，每 30 分鐘
			if at := time.Date(y, m, d+n, 17, 30+30*half, 0, 0, taipei); at.After(now) {
				slots = append(slots, at)
			}
		}
	}
	return slots, false, nil
}

func (s *Seeder) reservations(tx pgx.Tx) *reservation.Handler {
	return reservation.NewHandler(tx, noMail{}, url.URL{})
}

// noMail 不寄信：示範的客人都沒有留 email。
type noMail struct{}

func (noMail) Send(context.Context, mailer.Message) error { return nil }

// addPhotos 替還沒有照片的餐點加上照片。照片在外部網站，抓不到時只記錄下來，之後再執行一次就會補上。
func (s *Seeder) addPhotos(ctx context.Context, d data) error {
	brandID, err := s.brandID(ctx)
	if err != nil {
		return err
	}
	var missing []string
	if err := database.InBrand(ctx, s.DB, brandID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT name FROM menu_items WHERE image_key IS NULL")
		if err != nil {
			return err
		}
		missing, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		return fmt.Errorf("查詢沒有照片的餐點失敗：%w", err)
	}
	names := map[string][]string{} // 有些餐點共用同一張照片
	for _, c := range d.Categories {
		for _, i := range c.Items {
			if slices.Contains(missing, i.Name) {
				names[i.Photo] = append(names[i.Photo], i.Name)
			}
		}
	}

	var failed atomic.Int32
	var wg sync.WaitGroup
	limit := make(chan struct{}, 4) // 同時最多處理 4 張
	for photo, items := range names {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			if err := s.addPhoto(ctx, brandID, photo, items); err != nil {
				failed.Add(1)
				s.Log.Debug("加上照片失敗", "url", photo, "error", err)
			}
		})
	}
	wg.Wait()
	if n := failed.Load(); n > 0 {
		s.Log.Warn("有些照片沒有加上，再執行一次會補上", "failed", n, "total", len(names))
	} else if len(names) > 0 {
		s.Log.Info("加上照片", "count", len(names))
	}
	return nil
}

func (s *Seeder) addPhoto(ctx context.Context, brandID uuid.UUID, photo string, items []string) error {
	body, err := s.do(ctx, http.MethodGet, photo, nil)
	if err != nil {
		return err
	}
	key, err := s.upload(ctx, body)
	if err != nil {
		return err
	}
	return database.InBrand(ctx, s.DB, brandID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE menu_items SET image_key = $1 WHERE name = ANY($2) AND image_key IS NULL", key, items)
		return err
	})
}

// upload 和後台一樣，先取得上傳網址再上傳，回傳儲存餐點時要帶的 key。
func (s *Seeder) upload(ctx context.Context, photo []byte) (string, error) {
	res, err := menu.NewHandler(s.DB, s.Images).CreateImageUpload(ctx, apigen.CreateImageUploadRequestObject{
		Brand: Brand,
		Body:  &apigen.CreateImageUploadJSONRequestBody{ContentType: "image/jpeg", Size: len(photo)},
	})
	if err != nil {
		return "", err
	}
	target := res.(apigen.CreateImageUpload200JSONResponse)
	if _, err := s.do(ctx, http.MethodPut, target.UploadUrl, photo); err != nil {
		return "", err
	}
	return target.ImageKey, nil
}

func (s *Seeder) do(ctx context.Context, method, target string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("建立請求失敗：%w", err)
	}
	// 照片所在的網站不接受 Go 預設的名稱。
	req.Header.Set("User-Agent", "devseed/1.0")
	if method == http.MethodPut {
		req.Header.Set("Content-Type", "image/jpeg")
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("收到 HTTP %d", res.StatusCode)
	}
	return io.ReadAll(res.Body)
}
