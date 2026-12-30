// Command loadtest 模擬用餐尖峰，逐步增加門市數量，找出一台主機撐得住幾家（見 docs/load-test.md）。
//
// 每家門市 20 桌全滿：
//   - 每桌兩支手機開著點餐頁，每 15 秒查詢一次版本，有變動才重新讀取
//   - 三台門市裝置停在桌位、訂單與帳單，用即時更新的連線等通知，有變動就重新讀取
//   - 每分鐘 8 個動作：顧客點餐、店員上菜、結帳離席並換下一組客人
//
// 只能對 docker-compose.loadtest.yml 的環境執行：帳號由本機的登入服務產生。
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	tables          = 20
	phonesPerTable  = 2
	guestRefresh    = 15 * time.Second // 和網頁的 RefreshEvery 相同
	deviceRefresh   = time.Second      // 和網頁的 REFRESH_MS 相同
	actionsEvery    = time.Minute / 8  // 每家門市平均多久有一個動作
	rampUp          = guestRefresh     // 讓手機平均分散在一輪更新之內
	slowPage        = time.Second      // 頁面 95% 要在這個時間內回應，才算撐得住
	tooManyFailures = 0.01
)

// screens 是每台門市裝置停留的畫面，以及畫面上一定會有的文字。
var screens = []struct{ path, want string }{
	{"/pos/floor", "A20"},
	{"/pos/orders", "餐點"},
	{"/pos/bills", "實收"},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "loadtest:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	site := flag.String("site", "localhost:80", "網站的位址，所有子網域都連到這裡")
	idp := flag.String("idp", "http://localhost:8090", "本機登入服務的網址")
	stageList := flag.String("stages", "5,10,20,25,30,35,40,50,60,80", "每一階段的門市數量")
	duration := flag.Duration("duration", time.Minute, "每一階段量測多久")
	flag.Parse()

	stages, err := parseStages(*stageList)
	if err != nil {
		return err
	}
	c := newClient(*site)
	owner, err := c.signIn(ctx, *idp, "loadtest@example.com")
	if err != nil {
		return fmt.Errorf("登入失敗：%w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	defer running.Wait()
	defer cancel()

	started := 0
	for _, n := range stages {
		added, err := openLocations(ctx, c, owner, started, n)
		if err != nil {
			return err
		}
		started = n
		for _, l := range added {
			running.Go(func() { l.serve(ctx) })
		}
		if err := sleep(ctx, rampUp); err != nil {
			return err
		}
		c.stats.reset()
		usage, err := watchContainers(ctx, *duration)
		if err != nil {
			return err
		}
		r := c.stats.report()
		fmt.Printf("\n## %d 家門市\n\n%s\n%s", n, r.table(*duration), usage)
		if !r.healthy() {
			fmt.Printf("\n**%d 家門市時已經太慢或出錯，停止增加。**\n", n)
			if n == stages[0] {
				// 最小的階段就不行，多半是壓力測試或網站壞了，不是撐不住。要讓 CI 失敗才會有人看到。
				return errors.New("最小的階段就沒有通過，結果不能用")
			}
			break
		}
	}
	return nil
}

func parseStages(list string) (stages []int, err error) {
	for s := range strings.SplitSeq(list, ",") {
		n, err := strconv.Atoi(s)
		if err != nil || (len(stages) > 0 && n <= stages[len(stages)-1]) || n <= 0 {
			return nil, fmt.Errorf("階段要是由小到大的數字：%q", list)
		}
		stages = append(stages, n)
	}
	return stages, nil
}

func openLocations(ctx context.Context, c *client, owner string, from, to int) ([]*location, error) {
	locations := make([]*location, to-from)
	errs := make([]error, to-from)
	limit := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i := range to - from {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			locations[i], errs[i] = openLocation(ctx, c.from(shopIP(from+i)), owner)
		})
	}
	wg.Wait()
	return locations, errors.Join(errs...)
}

// shopIP 是第 n 家門市的網路。198.18.0.0/15 是保留給效能測試的位址。
func shopIP(n int) string { return fmt.Sprintf("198.18.%d.%d", n/256, n%256) }

// serve 讓一家門市的手機、裝置與店員同時動作，直到 ctx 結束。
func (l *location) serve(ctx context.Context) {
	var wg sync.WaitGroup
	for t := range l.tables {
		for range phonesPerTable {
			wg.Go(func() { l.phone(ctx, t) })
		}
	}
	for i, screen := range screens {
		wg.Go(func() { l.device(ctx, l.devices[i], screen.path, screen.want) })
	}
	wg.Go(func() { l.staff(ctx) })
	wg.Wait()
}

// phone 是一支開著點餐頁的手機。換了一組客人就是另一支手機，會重新打開頁面。
func (l *location) phone(ctx context.Context, table int) {
	if sleep(ctx, rand.N(guestRefresh)) != nil {
		return
	}
	every := time.NewTicker(guestRefresh)
	defer every.Stop()
	var link, shown string // 目前開著的頁面，以及畫面上的版本
	for {
		current := l.link(table)
		latest := ""
		if link == current {
			latest = l.c.version(ctx, link)
		}
		if link != current || (latest != "" && latest != shown) {
			link = current
			shown = l.versionOn(l.c.refresh(ctx, kindGuestPage, link, "", "餐點"))
		}
		select {
		case <-ctx.Done():
			return
		case <-every.C:
		}
	}
}

// pageVersion 是點餐頁傳給 RefreshEvery 的版本。
var pageVersion = regexp.MustCompile(`"version":"([^"]+)"`)

// versionOn 找出頁面上的版本。找不到代表頁面的格式變了，要算成失敗：
// 否則每次都會重新讀取，結果變差卻看不出原因。
func (l *location) versionOn(page string) string {
	if page == "" {
		return ""
	}
	found := pageVersion.FindStringSubmatch(page)
	if found == nil && strings.Contains(page, `"children":"用餐已結束"`) {
		return "" // 讀取時剛好離席，頁面不再更新。下一輪會換成新客人的頁面
	}
	if found == nil {
		l.c.stats.fail(kindGuestPage, "頁面上沒有版本")
		return ""
	}
	return found[1]
}

// device 是一台門市裝置：收到變動通知就重新讀取，一秒內的變動合併成一次。
func (l *location) device(ctx context.Context, cookie, screen, want string) {
	changed := make(chan struct{}, 1)
	go l.watch(ctx, cookie, changed)
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
		l.c.refresh(ctx, kindDevicePage, "http://app.localhost"+screen, cookie, want)
		if sleep(ctx, deviceRefresh) != nil {
			return
		}
	}
}

// watch 維持即時更新的連線，中斷就重新連線。
func (l *location) watch(ctx context.Context, cookie string, changed chan<- struct{}) {
	for ctx.Err() == nil {
		body, err := l.c.open(ctx, "http://app.localhost/pos/live", cookie)
		if err == nil {
			for lines := bufio.NewScanner(body); lines.Scan(); {
				if lines.Text() == "event: changed" {
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			}
			_ = body.Close()
		}
		if ctx.Err() == nil {
			l.c.stats.fail(kindLive, "即時更新的連線中斷")
		}
		_ = sleep(ctx, 5*time.Second)
	}
}

// staff 依比例執行點餐、上菜與換客。間隔是隨機的，門市之間不會剛好同時動作。
func (l *location) staff(ctx context.Context) {
	for sleep(ctx, time.Duration(rand.ExpFloat64()*float64(actionsEvery))) == nil {
		switch n := rand.IntN(8); {
		case n < 2:
			_ = l.order(ctx, rand.IntN(tables))
		case n < 7:
			_ = l.serveItem(ctx)
		default:
			_ = l.turnTable(ctx, rand.IntN(tables))
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
