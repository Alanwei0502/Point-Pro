package devprinter

import (
	"context"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"sync"
	"time"
)

// Web 讓開發的人用瀏覽器操作模擬的出單機：貼上網址、模擬缺紙，以及看印出來的單子。
type Web struct {
	apiURL string
	mux    *http.ServeMux

	mu       sync.Mutex
	printers []*Printer
}

// NewWeb 建立 Web。apiURL 是這個程式連得到的 API 網址，取代貼上的網址裡給店家用的網域。
func NewWeb(apiURL string) *Web {
	w := &Web{apiURL: apiURL, mux: http.NewServeMux()}
	w.mux.HandleFunc("GET /{$}", func(res http.ResponseWriter, _ *http.Request) { render(res, home, nil) })
	w.mux.HandleFunc("POST /{$}", w.add)
	w.mux.HandleFunc("GET /{id}", w.show)
	w.mux.HandleFunc("POST /{id}", w.set)
	w.mux.HandleFunc("GET /{id}/{page}", w.image)
	return w
}

func (w *Web) ServeHTTP(res http.ResponseWriter, req *http.Request) { w.mux.ServeHTTP(res, req) }

// Run 讓每一台出單機持續詢問，直到 ctx 結束。
func (w *Web) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		w.mu.Lock()
		printers := append([]*Printer(nil), w.printers...)
		w.mu.Unlock()
		for _, p := range printers {
			if p.Status() == off {
				continue
			}
			if _, err := p.Poll(ctx); err != nil {
				slog.Warn("devprinter poll failed", "error", err)
			}
		}
	}
}

// off 是關機：不詢問，伺服器過一會兒就會當成離線。
const off = "off"

func (w *Web) add(res http.ResponseWriter, req *http.Request) {
	pasted, err := url.Parse(req.FormValue("url"))
	if err != nil || pasted.Path == "" {
		http.Error(res, "網址不正確", http.StatusBadRequest)
		return
	}
	w.mu.Lock()
	w.printers = append(w.printers, New(w.apiURL+"/printers/"+url.PathEscape(path.Base(pasted.Path))))
	id := len(w.printers)
	w.mu.Unlock()
	http.Redirect(res, req, "/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (w *Web) printer(req *http.Request) *Printer {
	id, err := strconv.Atoi(req.PathValue("id"))
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil || id < 1 || id > len(w.printers) {
		return nil
	}
	return w.printers[id-1]
}

func (w *Web) show(res http.ResponseWriter, req *http.Request) {
	p := w.printer(req)
	if p == nil {
		http.NotFound(res, req)
		return
	}
	var pages []int
	for n := len(p.Printed()); n > 0; n-- { // 最新的在最上面
		pages = append(pages, n)
	}
	render(res, printerPage, map[string]any{
		"ID": req.PathValue("id"), "Status": p.Status(), "Pages": pages, "Drawer": p.Drawer(),
		"Choices": []struct{ Value, Label string }{{Ready, "正常"}, {PaperOut, "缺紙"}, {CoverOpen, "上蓋開啟"}, {off, "關機"}},
	})
}

func (w *Web) set(res http.ResponseWriter, req *http.Request) {
	p := w.printer(req)
	if p == nil {
		http.NotFound(res, req)
		return
	}
	p.SetStatus(req.FormValue("status"))
	http.Redirect(res, req, req.URL.Path, http.StatusSeeOther)
}

func (w *Web) image(res http.ResponseWriter, req *http.Request) {
	p := w.printer(req)
	n, err := strconv.Atoi(req.PathValue("page"))
	if p == nil || err != nil || n < 1 || n > len(p.Printed()) {
		http.NotFound(res, req)
		return
	}
	res.Header().Set("Content-Type", "image/png")
	_, _ = res.Write(p.Printed()[n-1].Image)
}

func render(res http.ResponseWriter, t *template.Template, data any) {
	res.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(res, data); err != nil {
		slog.Error("devprinter page", "error", err)
	}
}

var home = template.Must(template.New("home").Parse(`<!doctype html><html lang="zh-Hant"><meta charset="utf-8">
<title>模擬出單機</title><body style="font-family:sans-serif;max-width:640px;margin:40px auto">
<h1>模擬出單機</h1>
<form method="post"><label>出單機的網址<br><input name="url" size="60" required></label> <button>連線</button></form>`))

var printerPage = template.Must(template.New("printer").Parse(`<!doctype html><html lang="zh-Hant"><meta charset="utf-8">
<meta http-equiv="refresh" content="2"><title>模擬出單機</title><body style="font-family:sans-serif;max-width:640px;margin:40px auto">
<h1>模擬出單機 {{.ID}}</h1>
<form method="post">{{$now := .Status}}{{range .Choices}}<button name="status" value="{{.Value}}" aria-pressed="{{eq .Value $now}}">{{if eq .Value $now}}● {{end}}{{.Label}}</button> {{end}}</form>
<p>印了 {{len .Pages}} 張</p><p>錢櫃開了 {{.Drawer}} 次</p>
{{$id := .ID}}{{range .Pages}}<p><img src="/{{$id}}/{{.}}" alt="第 {{.}} 張" style="border:1px solid #ccc;width:384px"></p>{{end}}`))
