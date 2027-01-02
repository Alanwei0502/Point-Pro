package visit_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

// setLocalHour 換掉門市的時區，讓現在是當地的 hour 點多。程式用的是真的時鐘，所以改的是時區。
func (f fixture) setLocalHour(t *testing.T, hour int) {
	t.Helper()
	// UTC-12 到 UTC+11 剛好涵蓋每一個小時。Etc/GMT 的正負號和一般的寫法相反：Etc/GMT-8 是 UTC+8。
	offset := (hour-time.Now().UTC().Hour()+36)%24 - 12
	if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE locations SET timezone = $1 WHERE slug = 'main'", fmt.Sprintf("Etc/GMT%+d", -offset)); err != nil {
		t.Fatal(err)
	}
}

// wantNext 確認座位圖上這張桌子寫的是 startsIn 之後開始的訂位；nil 是沒有寫。
func (f fixture) wantNext(t *testing.T, table uuid.UUID, startsIn *time.Duration) {
	t.Helper()
	for _, x := range f.floor(t).Tables {
		if x.Id != table {
			continue
		}
		switch got := x.NextReservationAt; {
		case startsIn == nil && got != nil:
			t.Errorf("%s 不應該寫訂位，收到 %s", x.Name, got)
		case startsIn != nil && got == nil:
			t.Errorf("%s 應該寫 %s 之後的訂位，實際沒有", x.Name, *startsIn)
		case startsIn != nil && time.Until(*got).Round(time.Hour/2) != *startsIn:
			t.Errorf("%s 應該寫 %s 之後的訂位，收到 %s 之後", x.Name, *startsIn, time.Until(*got))
		}
		return
	}
	t.Fatalf("座位圖沒有這張桌子：%s", table)
}

// 座位圖與選桌只寫訂位的時間、不寫日期，所以別天的訂位不能出現。
func TestFloorShowsTodaysReservations(t *testing.T) {
	t.Parallel()
	f := setup(t)
	const tomorrow = 23 * time.Hour // 明天的同一個時段，早一個小時

	t.Run("只有明天的訂位，不會寫在今天的座位圖上", func(t *testing.T) {
		f.setLocalHour(t, 19)
		f.reserve(t, f.a1, tomorrow)
		f.wantNext(t, f.a1, nil)
	})

	t.Run("今天與明天都有，寫今天的；今天的取消之後不會換成明天的", func(t *testing.T) {
		f.setLocalHour(t, 19)
		f.reserve(t, f.a2, tomorrow)
		id := f.reserve(t, f.a2, 2*time.Hour)
		f.wantNext(t, f.a2, new(2*time.Hour))
		apitest.Want[any](t, f.API, http.StatusNoContent, post(main+"/reservations/"+id.String()+"/cancel", nil))
		f.wantNext(t, f.a2, nil)
	})

	t.Run("正在進行中的訂位要寫出來，過了午夜也一樣", func(t *testing.T) {
		f.reserve(t, f.a3, -time.Hour)
		for _, hour := range []int{19, 0} {
			f.setLocalHour(t, hour)
			f.wantNext(t, f.a3, new(-time.Hour))
		}
	})

	t.Run("是不是今天，看門市當地的日期", func(t *testing.T) {
		a4 := f.AddTable(t, main, amy, "A4", 4)
		f.reserve(t, a4, 4*time.Hour)
		f.setLocalHour(t, 19) // 當地 23 點多
		f.wantNext(t, a4, new(4*time.Hour))
		f.setLocalHour(t, 21) // 當地隔天 1 點多
		f.wantNext(t, a4, nil)
	})

	t.Run("午夜前帶位：午夜後馬上有訂位的桌子要寫出來，現場客只能坐到那時候", func(t *testing.T) {
		a5 := f.AddTable(t, main, amy, "A5", 4)
		f.reserve(t, a5, time.Hour)
		f.setLocalHour(t, 23)
		f.wantNext(t, a5, new(time.Hour))
		f.seat(t, nil, a5)
		var minutes float64
		if err := f.DB.Admin.QueryRow(t.Context(),
			"SELECT extract(epoch FROM upper(period) - lower(period)) / 60 FROM table_holds WHERE visit_id IS NOT NULL AND table_id = $1", a5).Scan(&minutes); err != nil {
			t.Fatal(err)
		}
		if minutes < 59 || minutes > 60 {
			t.Errorf("應該佔用到訂位開始（約 60 分鐘），實際 %.1f 分鐘", minutes)
		}
	})
}
