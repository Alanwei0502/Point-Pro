// Package live 讓門市的畫面即時更新：資料改變時，通知正在看這家門市的瀏覽器重新讀取。
//
//	領域程式在交易裡呼叫 Publish → PostgreSQL 在 commit 後送出 NOTIFY
//	→ 每個 API 程序的 Hub 收到 → 轉給訂閱這家門市的 SSE 連線
//
// 事件只說「有變動」，不帶任何資料。
package live

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
)

// Publish 通知門市的資料有變動。和變動本身用同一個交易，復原時就不會通知。
func Publish(ctx context.Context, q *dbgen.Queries, locationID uuid.UUID) error {
	if err := q.NotifyLocationChanged(ctx, locationID); err != nil {
		return fmt.Errorf("送出變動通知失敗：%w", err)
	}
	return nil
}

// PublishBrand 通知品牌的每一家門市，用在所有門市共用的資料，例如菜單。
func PublishBrand(ctx context.Context, q *dbgen.Queries, brandID uuid.UUID) error {
	if err := q.NotifyBrandChanged(ctx, brandID); err != nil {
		return fmt.Errorf("送出變動通知失敗：%w", err)
	}
	return nil
}

// Hub 把資料庫的通知分給訂閱的人。
type Hub struct {
	mu          sync.Mutex
	subscribers map[uuid.UUID]map[chan struct{}]bool // 以門市 ID 為鍵
	closed      chan struct{}
	closeOnce   sync.Once
}

// NewHub 建立 Hub。要另外執行 Listen 才會收到通知。
func NewHub() *Hub {
	return &Hub{subscribers: map[uuid.UUID]map[chan struct{}]bool{}, closed: make(chan struct{})}
}

// Close 讓所有訂閱的連線結束。關閉伺服器時呼叫，否則長連線會讓關閉一直等到逾時。
func (h *Hub) Close() { h.closeOnce.Do(func() { close(h.closed) }) }

// subscribe 訂閱一家門市。channel 只留一格：來不及處理時，多個變動合併成一次。
func (h *Hub) subscribe(locationID uuid.UUID) (changes <-chan struct{}, cancel func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subscribers[locationID] == nil {
		h.subscribers[locationID] = map[chan struct{}]bool{}
	}
	h.subscribers[locationID][ch] = true
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subscribers[locationID], ch)
		if len(h.subscribers[locationID]) == 0 {
			delete(h.subscribers, locationID)
		}
	}
}

func (h *Hub) notify(locationID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subscribers[locationID] {
		signal(ch)
	}
}

func (h *Hub) notifyAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, channels := range h.subscribers {
		for ch := range channels {
			signal(ch)
		}
	}
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default: // 已經有一個還沒處理，合併。
	}
}

// Listen 持續接收資料庫的通知，直到 ctx 結束。連線中斷會自動重連。
func (h *Hub) Listen(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	for {
		err := h.listen(ctx, pool)
		if ctx.Err() != nil {
			return
		}
		logger.Error("live updates interrupted", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (h *Hub) listen(ctx context.Context, pool *pgxpool.Pool) error {
	acquired, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("取得資料庫連線失敗：%w", err)
	}
	// 這條連線會一直使用，從連線池拿出來，不佔一般查詢的名額。
	conn := acquired.Hijack()
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "LISTEN location_changed"); err != nil {
		return fmt.Errorf("訂閱通知失敗：%w", err)
	}
	h.notifyAll() // 斷線期間的通知不會補送，請大家都重新讀取一次。
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("接收通知失敗：%w", err)
		}
		if id, err := uuid.Parse(n.Payload); err == nil {
			h.notify(id)
		}
	}
}
