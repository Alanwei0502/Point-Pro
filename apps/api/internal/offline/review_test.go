package offline_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

func (f fixture) review(t *testing.T) apigen.OfflineReview {
	t.Helper()
	return apitest.Want[apigen.OfflineReview](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/offline-records", Operator: f.operator})
}

func (f fixture) resolve(id uuid.UUID, number string) apitest.Request {
	return f.post(main+"/offline-records/"+id.String()+"/resolve", apigen.PinCredential{EmployeeNumber: number, Pin: good})
}

// 情境見 https://github.com/Alanwei0502/takotable/issues/262。
func TestReviewOfflineRecords(t *testing.T) {
	f := setup(t)

	// Given 一筆正常的、一桌付過 LINE Pay 又付現金、一組想坐的桌子被坐走了
	fine := f.send(t, "", takeoutRecord(3*time.Minute, "王", f.soupLine(50, 1)))
	payTakeout := record(3 * time.Minute)
	payTakeout.Pay = &apigen.OfflinePayment{OrderId: &fine, Total: 50}
	f.send(t, "", payTakeout)
	if got := f.review(t); len(got.Records) != 0 || got.MissingRegister != nil {
		t.Errorf("都對得上時不應該列出：%+v", got)
	}

	visit := f.seat(t, f.a1)
	f.order(t, visit, 50, line(f.soup, 1))
	apitest.Want[any](t, f.API, http.StatusCreated, f.post(visitPath(visit)+"/checkout", apigen.CheckoutInput{ExpectedTotal: 55, Method: apigen.CheckoutInputMethodCard}))
	twice := f.send(t, apigen.OfflineAlreadyPaid, payRecord(2*time.Minute, visit, 55, 5))
	walkIn := f.send(t, apigen.OfflineTableTaken, seatRecord(time.Minute, f.a1))

	t.Run("寫出是哪一桌、誰收的、收了多少", func(t *testing.T) {
		got := f.review(t).Records
		if len(got) != 2 {
			t.Fatalf("應該有兩筆，舊的在前面：%+v", got)
		}
		if r := got[0]; r.Id != twice || r.Kind != apigen.OfflineKindPay || r.Issue != apigen.OfflineAlreadyPaid || *r.Total != 55 || *r.Due != 55 ||
			r.Operator != "小陳" || strings.Join(r.Tables, "") != "A1" || !r.Seated || *r.VisitId != visit {
			t.Errorf("重複收的內容不正確：%+v", r)
		}
		// 沒有坐到的寫出原本想坐的桌子，而且可以到那一組來客換桌。
		if r := got[1]; r.Id != walkIn || strings.Join(r.Tables, "") != "A1" || !r.Seated || *r.VisitId != walkIn {
			t.Errorf("沒有坐到的內容不正確：%+v", r)
		}
		info := apitest.Want[apigen.DeviceInfo](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: "/device", Device: f.device})
		if info.Unconfirmed != 2 {
			t.Errorf("每一頁都要提醒還有兩筆，收到 %d", info.Unconfirmed)
		}
	})

	t.Run("帳單標示哪幾張是離線時收的", func(t *testing.T) {
		offline := map[int]bool{}
		for _, b := range f.bills(t, taipei(time.Now())).Bills {
			offline[b.Total] = b.Offline
		}
		if !offline[50] || offline[55] {
			t.Errorf("只有 50 元那張是離線收的：%v", offline)
		}
		today := taipei(time.Now())
		csv := f.Do(t, f.as("GET", main+"/sales/export?from="+today+"&until="+today, nil)).Body.String()
		for line := range strings.Lines(csv) {
			if strings.Contains(line, "小計") {
				continue
			}
			if got := strings.Contains(line, "離線"); got != strings.Contains(line, "外帶") {
				t.Errorf("匯出的 CSV 只有離線收的那張要標示：%s", line)
			}
		}
	})

	t.Run("店員不能自己標示，PIN 錯了也不行", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "approver_not_manager", f.resolve(twice, "101"))
		wrong := f.resolve(twice, "1")
		wrong.Body = apigen.PinCredential{EmployeeNumber: "1", Pin: "000000"}
		if res := f.Do(t, wrong); res.Code < 400 {
			t.Errorf("PIN 錯了不應該成功：%d", res.Code)
		}
		if len(f.review(t).Records) != 2 {
			t.Error("兩筆都應該還在")
		}
	})

	t.Run("兩個人同時按，只記錄一次", func(t *testing.T) {
		codes := f.Together(t, "offline_records", f.resolve(twice, "1"), f.resolve(twice, "1"))
		if codes[0]+codes[1] != http.StatusNoContent+http.StatusNotFound {
			t.Errorf("應該一個成功、一個找不到：%v", codes)
		}
		var logs int
		f.scan(t, &logs, "SELECT count(*) FROM audit_logs WHERE action = 'offline_record_resolved'")
		if got := f.review(t).Records; logs != 1 || len(got) != 1 || got[0].Id != walkIn {
			t.Errorf("應該剩一筆、留下一筆操作紀錄，收到 %d 筆：%+v", logs, got)
		}
		var kept bool
		f.scan(t, &kept, "SELECT resolved_at IS NOT NULL FROM offline_records WHERE id = $1", twice)
		if !kept {
			t.Error("紀錄應該保留")
		}
	})

	t.Run("對得上的不能標示", func(t *testing.T) {
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", f.resolve(fine, "1"))
	})
}

func TestMissingRegister(t *testing.T) {
	f := setup(t)
	for _, tt := range []struct {
		name     string
		watching bool
		ago      string
		missing  bool
	}{
		{"剛剛才回報", true, "10 seconds", false},
		{"開著的時候突然沒有消息", true, "2 minutes", true},
		{"正常關掉螢幕", false, "2 minutes", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := f.DB.Admin.Exec(t.Context(), "UPDATE devices SET watching = $1, reported_at = now() - $2::interval WHERE id = $3", tt.watching, tt.ago, f.deviceID); err != nil {
				t.Fatal(err)
			}
			if got := f.review(t).MissingRegister; (got != nil) != tt.missing || (got != nil && *got != "櫃台") {
				t.Errorf("預期 %v，收到 %v", tt.missing, got)
			}
		})
	}
}
