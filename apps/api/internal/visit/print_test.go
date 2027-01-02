package visit_test

import (
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
	"github.com/Alanwei0502/takotable/apps/api/internal/devprinter"
)

// 入座時列印點餐 QR code。情境見 https://github.com/Alanwei0502/takotable/issues/185。

func (f fixture) machine(t *testing.T, location, name string) (uuid.UUID, *devprinter.Printer) {
	t.Helper()
	address := apitest.Want[apigen.PrinterAddress](t, f.API, http.StatusCreated, post(location+"/printers", apigen.NewPrinter{Name: name})).Url
	list := apitest.Want[[]apigen.Printer](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: location + "/printers", As: amy})
	return list[len(list)-1].Id, devprinter.New(f.URL + "/printers/" + path.Base(address))
}

func qrPrinting(id *uuid.UUID, onSeating bool) apitest.Request {
	return apitest.Request{Method: "PUT", Path: main + "/counter-printing", As: amy, Body: apigen.CounterPrinting{QrPrinterId: id, PrintQrOnSeating: onSeating}}
}

func setupQR(t *testing.T, onSeating bool) (fixture, uuid.UUID, *devprinter.Printer) {
	t.Helper()
	f := setup(t)
	id, p := f.machine(t, main, "櫃台")
	apitest.Want[any](t, f.API, http.StatusNoContent, qrPrinting(&id, onSeating))
	return f, id, p
}

func reprint(visit string) apitest.Request { return post(visit+"/order-link/print", nil) }

// wantPages 讓出單機把工作做完，確認到目前為止總共印了幾張。
func wantPages(t *testing.T, what string, p *devprinter.Printer, pages int) {
	t.Helper()
	for range 20 {
		worked, err := p.Poll(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			if got := len(p.Printed()); got != pages {
				t.Errorf("%s：預期共印 %d 張，實際 %d 張", what, pages, got)
			}
			return
		}
	}
	t.Fatalf("%s：一直拿到工作，沒有停下來", what)
}

// waiting 是還沒印的單子，由舊到新：上面的文字，以及 QR code 裡的憑證。
func (f fixture) waiting(t *testing.T) (texts, tokens []string) {
	t.Helper()
	rows, err := f.DB.Admin.Query(t.Context(), `
		SELECT (SELECT string_agg(COALESCE(l->>'text', l->>'qr', '--'), E'\n') FROM jsonb_array_elements(content->'lines') l),
		       (SELECT l->>'qr' FROM jsonb_array_elements(content->'lines') l WHERE l ? 'qr')
		FROM print_jobs WHERE finished_at IS NULL ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var text, link string
		if err := rows.Scan(&text, &link); err != nil {
			t.Fatal(err)
		}
		token, ok := strings.CutPrefix(link, "http://sushi-go.takotable.test/o/")
		if !ok {
			t.Fatalf("點餐網址不正確：%s", link)
		}
		texts, tokens = append(texts, strings.Replace(text, link, "QR", 1)), append(tokens, token)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return texts, tokens
}

func (f fixture) opensAt(t *testing.T, token string, tables ...string) {
	t.Helper()
	v := apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, lookup(token))
	if v.Ended || !slices.Equal(v.Tables, tables) {
		t.Errorf("預期掃描後是 %v 的點餐頁，實際 %+v", tables, v)
	}
}

func TestPrintOnSeating(t *testing.T) {
	t.Parallel()

	t.Run("入座就印一張，掃描後能點餐", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		f.seat(t, nil, f.a1, f.a2)
		texts, tokens := f.waiting(t)
		want := "sushi-go\n總店\n--\n桌位 A1、A2\nQR\n用手機掃描點餐，同桌都可以掃\n離席後失效"
		if len(texts) != 1 || texts[0] != want {
			t.Fatalf("預期 %q，實際 %q", want, texts)
		}
		f.opensAt(t, tokens[0], "A1", "A2")
		wantPages(t, "入座", p, 1)
		if texts, _ := f.waiting(t); len(texts) != 0 {
			t.Error("印完之後，憑證不應該留在資料庫")
		}
	})

	t.Run("訂位的客人入座也印", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		id := f.reserve(t, f.a1, 0)
		f.seat(t, &id, f.a1)
		wantPages(t, "訂位入座", p, 1)
	})

	t.Run("沒有開啟、沒有設定，或出單機已經移除時不印，入座照常", func(t *testing.T) {
		t.Parallel()
		f, id, p := setupQR(t, false)
		f.seat(t, nil, f.a1)
		wantPages(t, "只有手動", p, 0)
		apitest.Want[any](t, f.API, http.StatusNoContent, qrPrinting(nil, false))
		f.seat(t, nil, f.a2)
		wantPages(t, "沒有設定", p, 0)
		apitest.Want[any](t, f.API, http.StatusNoContent, qrPrinting(&id, true))
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/printers/" + id.String(), As: amy})
		f.seat(t, nil, f.a3)
		if texts, _ := f.waiting(t); len(texts) != 0 {
			t.Errorf("預期沒有單子，實際 %q", texts)
		}
	})

	t.Run("兩位店員同時帶到同一張桌子，只有成功的那一組會印", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		codes := f.Together(t, "locations", seat(nil, f.a1), seat(nil, f.a1, f.a2))
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
			t.Fatalf("預期一組成功，實際 %v", codes)
		}
		wantPages(t, "同時入座", p, 1)
		apitest.WantError(t, f.API, http.StatusConflict, "table_occupied", seat(nil, f.a1))
		wantPages(t, "被拒絕的入座", p, 1)
	})

	t.Run("換桌不重印，原本的仍然有效", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		visit := f.seat(t, nil, f.a1)
		_, tokens := f.waiting(t)
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: visit + "/tables", As: amy, Body: apigen.VisitTablesInput{TableIds: []uuid.UUID{f.a2}},
		})
		wantPages(t, "換桌", p, 1)
		f.opensAt(t, tokens[0], "A2")
	})
}

func TestReprintOrderLink(t *testing.T) {
	t.Parallel()

	t.Run("補印不限次數，新舊與螢幕上的都能點餐", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		visit := f.seat(t, nil, f.a1)
		screen := f.qr(t, visit)
		for range 2 {
			apitest.Want[any](t, f.API, http.StatusNoContent, reprint(visit))
		}
		_, tokens := f.waiting(t)
		if len(tokens) != 3 || tokens[0] == tokens[1] || tokens[1] == tokens[2] {
			t.Fatalf("預期三張不同的 QR code，實際 %d 張", len(tokens))
		}
		for _, token := range append(tokens, screen) {
			f.opensAt(t, token, "A1")
		}
		wantPages(t, "補印", p, 3)
	})

	t.Run("離席後紙上的失效，也不能再補印", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		visit := f.seat(t, nil, f.a1)
		_, tokens := f.waiting(t)
		wantPages(t, "入座", p, 1)
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		if v := apitest.Want[apigen.GuestVisit](t, f.API, http.StatusOK, lookup(tokens[0])); !v.Ended {
			t.Error("離席後紙上的 QR code 應該失效")
		}
		apitest.WantError(t, f.API, http.StatusConflict, "visit_ended", reprint(visit))
		wantPages(t, "離席後", p, 1)
	})

	t.Run("出單機恢復時客人已經離席，不再印；其他桌照常", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		left := f.seat(t, nil, f.a1)
		f.seat(t, nil, f.a2)
		apitest.Want[any](t, f.API, http.StatusNoContent, post(left+"/end", nil))
		wantPages(t, "恢復連線", p, 1)
	})

	t.Run("印完但回報失敗，離席後不會再印一次，也不會擋住後面的", func(t *testing.T) {
		t.Parallel()
		f, _, p := setupQR(t, true)
		visit := f.seat(t, nil, f.a1)
		p.LoseNextConfirmation()
		if _, err := p.Poll(t.Context()); err != nil {
			t.Fatal(err)
		}
		before := len(p.Printed())
		apitest.Want[any](t, f.API, http.StatusNoContent, post(visit+"/end", nil))
		wantPages(t, "離席後", p, before)
		f.seat(t, nil, f.a1)
		wantPages(t, "下一組客人", p, before+1)
	})

	t.Run("沒有設定出單機、別家門市與別的品牌", func(t *testing.T) {
		t.Parallel()
		f, id, p := setupQR(t, false)
		visit := f.seat(t, nil, f.a1)
		elsewhere, _ := f.machine(t, other, "台北的")
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{
			Method: "PUT", Path: other + "/counter-printing", As: amy, Body: apigen.CounterPrinting{QrPrinterId: &elsewhere},
		})
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", reprint(strings.Replace(visit, main, other, 1)))
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", reprint(main+"/visits/"+uuid.NewString()))
		byBen := reprint(visit)
		byBen.As = ben
		apitest.WantError(t, f.API, http.StatusNotFound, "not_found", byBen)
		apitest.Want[any](t, f.API, http.StatusNoContent, reprint(visit))
		wantPages(t, "手動印", p, 1)
		apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/printers/" + id.String(), As: amy})
		apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "qr_printer_missing", reprint(visit))
	})
}

func TestQRPrintingSettings(t *testing.T) {
	t.Parallel()
	f, id, _ := setupQR(t, true)
	get := func() apigen.CounterPrinting {
		t.Helper()
		return apitest.Want[apigen.CounterPrinting](t, f.API, http.StatusOK, apitest.Request{Method: "GET", Path: main + "/counter-printing", As: amy})
	}
	if got := get(); got.QrPrinterId == nil || *got.QrPrinterId != id || !got.PrintQrOnSeating || got.ReceiptPrinterId != nil {
		t.Errorf("設定不正確：%+v", got)
	}
	elsewhere, _ := f.machine(t, other, "台北的")
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "printer_not_found", qrPrinting(&elsewhere, true))
	apitest.WantError(t, f.API, http.StatusUnprocessableEntity, "qr_printer_missing", qrPrinting(nil, true))

	// 移除之後當作沒有設定，店長重新儲存其他欄位時才不會被擋下。
	apitest.Want[any](t, f.API, http.StatusNoContent, apitest.Request{Method: "DELETE", Path: main + "/printers/" + id.String(), As: amy})
	if got := get(); got.QrPrinterId != nil || got.PrintQrOnSeating {
		t.Errorf("出單機移除後應該當作沒有設定：%+v", got)
	}
}
