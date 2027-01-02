package offline_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

func TestOfflinePractice(t *testing.T) {
	f := setup(t)
	practiced := func() *time.Time {
		t.Helper()
		for _, d := range apitest.Want[[]apigen.Device](t, f.API, http.StatusOK, f.as("GET", main+"/devices", nil)) {
			if d.Id == f.deviceID {
				return d.PracticedAt
			} else if d.PracticedAt != nil {
				t.Errorf("只有練習過的那一台要有時間：%+v", d)
			}
		}
		t.Fatal("找不到離線收銀機")
		return nil
	}
	if got := practiced(); got != nil {
		t.Errorf("還沒有練習過：%v", got)
	}
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "POST", Path: "/device/offline-practice", Device: f.device})
	if got := practiced(); got == nil || time.Since(*got) > time.Minute {
		t.Errorf("應該是剛剛：%v", got)
	}
}
