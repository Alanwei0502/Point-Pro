package live

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

const (
	// CloudFront 會切斷 30 秒沒有資料的連線（ADR-0007）。
	// 瀏覽器也靠它判斷連線是否還在，調整時要一起改網頁的 SILENCE_MS（src/lib/live.ts）。
	heartbeat = 15 * time.Second
	// 定期結束連線讓瀏覽器重連，權限才會重新檢查。
	maxDuration = time.Hour
)

// Handler 處理即時更新的 API。
type Handler struct {
	db  database.Beginner
	hub *Hub
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, hub *Hub) *Handler { return &Handler{db: db, hub: hub} }

// WatchLocation 開啟一條 SSE 連線，門市的資料有變動時送出 changed 事件。
func (h *Handler) WatchLocation(ctx context.Context, req apigen.WatchLocationRequestObject) (apigen.WatchLocationResponseObject, error) {
	var locationID uuid.UUID
	// 只在開始時查一次權限，之後不佔用資料庫連線。
	err := access.InLocation(ctx, h.db, req.Brand, req.Location, func(_ pgx.Tx, _ access.Member, l dbgen.Location) error {
		locationID = l.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return stream{ctx: ctx, hub: h.hub, locationID: locationID}, nil
}

// stream 代替產生的回應型別：每個事件都要立刻送出，不能等到緩衝區滿。
type stream struct {
	ctx        context.Context
	hub        *Hub
	locationID uuid.UUID
}

// VisitWatchLocationResponse 持續寫入事件，直到瀏覽器離開、伺服器關閉或到達時間上限。
func (s stream) VisitWatchLocationResponse(w http.ResponseWriter) error {
	changes, cancel := s.hub.subscribe(s.locationID)
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	// no-transform：中間的代理與 Next.js 不能壓縮，壓縮會先累積資料才送出。
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.WriteHeader(http.StatusOK)
	out := http.NewResponseController(w)
	// 寫入失敗代表瀏覽器已經離開，不是伺服器的錯誤，直接結束。
	send := func(text string) bool {
		_, err := io.WriteString(w, text)
		return err == nil && out.Flush() == nil
	}
	if !send(": connected\n\n") {
		return nil
	}

	ping := time.NewTicker(heartbeat)
	defer ping.Stop()
	end := time.NewTimer(maxDuration)
	defer end.Stop()
	for {
		text := "event: ping\ndata:\n\n" // 不能用註解（: 開頭），瀏覽器的程式收不到
		select {
		case <-s.ctx.Done():
			return nil
		case <-s.hub.closed:
			return nil
		case <-end.C:
			return nil
		case <-changes:
			text = "event: changed\ndata:\n\n"
		case <-ping.C:
		}
		if !send(text) {
			return nil
		}
	}
}
