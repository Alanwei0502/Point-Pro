package httpserver

import (
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// clientIPHeader 是顧客真正的 IP，由 Caddy 填入（會蓋掉使用者自己送的），
// 經過 Next.js 的請求由 Next.js 轉送。API 只看得到前一站的位址，所以不能用連線的來源判斷。
const clientIPHeader = "X-Real-IP"

// 線上訂位不用登入，而且會佔用桌位、寄信給填寫的信箱，所以限制每個 IP 的次數。
// 同一家公司或電信業者的使用者可能共用 IP，不能訂得太緊。
const guestBookingWindow = time.Hour

var guestBookingLimits = map[string]int{
	"/shops/:brand/locations/:location/reservations": 10,
	// 付款之前就會保留取餐時間，所以用同樣的限制，各自計算。
	"/shops/:brand/locations/:location/takeout-orders": 10,
	// 候位的人都在店門口，可能共用店裡的 Wi-Fi；店員也看得到是誰，可以移除或停止開放。
	"/shops/:brand/locations/:location/waitlist": 60,
}

// 不用登入的 API 任何人都能呼叫，所以限制每個 IP 的次數，一個人才不能占滿主機。
// 整間店的客人可能共用一個 Wi-Fi 的 IP：60 桌、每桌兩支手機、每 15 秒查詢一次，是每分鐘 480 次。
const (
	publicLimit  = 600
	publicWindow = time.Minute
)

// limitPublic 擋下同一個 IP 太頻繁的公開請求。哪些是公開的由契約決定（validate.go）。
func limitPublic(logger *slog.Logger) gin.HandlerFunc {
	limiter := newRateLimiter(publicLimit, publicWindow)
	return func(c *gin.Context) {
		// 從外面來的請求都經過 Caddy，一定有這個標頭。沒有的是 Next.js 自己讀取共用的資料，
		// 例如公開菜單的快取；算在一起的話，所有顧客會共用同一個額度。
		if !c.GetBool(publicKey) || c.GetHeader(clientIPHeader) == "" {
			return
		}
		if !limiter.allow(ipKey(c.ClientIP()), time.Now()) {
			apierr.Write(c, logger, &apierr.Error{
				Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "too many requests from this address",
			})
		}
	}
}

// limitGuestBookings 擋下同一個 IP 太頻繁的線上訂位、線上外帶與候位。
func limitGuestBookings(logger *slog.Logger) gin.HandlerFunc {
	limiters := map[string]*rateLimiter{}
	for path, limit := range guestBookingLimits {
		limiters[path] = newRateLimiter(limit, guestBookingWindow)
	}
	return func(c *gin.Context) {
		limiter := limiters[c.FullPath()]
		if c.Request.Method != http.MethodPost || limiter == nil {
			return
		}
		if !limiter.allow(ipKey(c.ClientIP()), time.Now()) {
			apierr.Write(c, logger, apierr.TooManyRequests("too many booking attempts from this address"))
		}
	}
}

// rateLimiter 計算每個 key 在一段時間內的次數。只放在記憶體：正式環境只有一個 API 程序，
// 重新部署會歸零，但不用為了限流把 IP 存進資料庫。
type rateLimiter struct {
	limit  int
	window time.Duration

	mu        sync.Mutex
	counters  map[string]counter
	nextSweep time.Time
}

type counter struct {
	count   int
	resetAt time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, counters: map[string]counter{}}
}

func (l *rateLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	// 清掉已經過期的，記憶體才不會一直增加。
	if !now.Before(l.nextSweep) {
		for k, c := range l.counters {
			if !now.Before(c.resetAt) {
				delete(l.counters, k)
			}
		}
		l.nextSweep = now.Add(l.window)
	}
	c, ok := l.counters[key]
	if !ok || !now.Before(c.resetAt) {
		c = counter{resetAt: now.Add(l.window)}
	}
	if c.count >= l.limit {
		return false
	}
	c.count++
	l.counters[key] = c
	return true
}

// ipKey 把同一個使用者的位址歸成同一個 key：IPv6 一戶就有整個 /64，只看完整位址等於沒有限制。
func ipKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if addr = addr.Unmap(); addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.WithZone("").Prefix(64)
	if err != nil {
		return ip
	}
	return prefix.String()
}
