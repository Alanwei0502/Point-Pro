package printer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/dbgen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/live"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/token"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/ticket"
)

// Star CloudPRNT 的三個請求，都打同一個網址：POST 詢問、GET 取走工作、DELETE 回報結果。
// 格式由 Star 決定，所以不放在 openapi.yaml：
// https://star-m.jp/products/s_print/sdk/StarCloudPRNT/manual/en/protocol-guide.html
//
// 取走之後沒有回報就會再給一次，所以可能重複、不會遺漏。缺紙或上蓋開啟時出單機不會回報結果，
// 只在詢問時說明狀況，恢復後自己再來取同一件。

// Path 是出單機連線的路徑（gin 的格式）。
const Path = "/printers/:token"

const mediaType = "image/png"

var errNoJob = errors.New("沒有要印的工作")

// Poll 回答出單機有沒有工作，並記下它的狀況。
func (h *Handler) Poll(c *gin.Context) {
	var body struct {
		StatusCode         string `json:"statusCode"`
		PrintingInProgress bool   `json:"printingInProgress"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err := json.NewDecoder(c.Request.Body).Decode(&body); err != nil {
		apierr.Write(c, h.logger, &apierr.Error{Status: http.StatusBadRequest, Code: "invalid_request", Message: "body is not a CloudPRNT poll"})
		return
	}
	// 出單機忽略不認得的欄位。沒有工作時只回 jobReady。
	type reply struct {
		JobReady   bool     `json:"jobReady"`
		MediaTypes []string `json:"mediaTypes,omitempty"`
		JobToken   string   `json:"jobToken,omitempty"`
	}
	var res reply
	err := h.asPrinter(c, func(ctx context.Context, q *dbgen.Queries, p dbgen.LockPrinterByTokenRow) error {
		now := problem(body.StatusCode)
		if err := q.RecordPoll(ctx, dbgen.RecordPollParams{ID: p.ID, Problem: now}); err != nil {
			return fmt.Errorf("記錄出單機的狀況失敗：%w", err)
		}
		// 每幾秒就問一次，狀況改變時才通知門市裝置。
		if p.Offline || deref(now) != deref(p.Problem) {
			if err := live.Publish(ctx, q, p.LocationID); err != nil {
				return err
			}
		}
		if body.PrintingInProgress {
			return nil // 還在印上一張，這時再給就會重複。
		}
		job, err := next(ctx, q, p.ID)
		if errors.Is(err, errNoJob) {
			return nil
		}
		res = reply{JobReady: err == nil, MediaTypes: []string{mediaType}, JobToken: job.ID.String()}
		return err
	})
	if err != nil {
		apierr.Write(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Take 把工作畫成圖片交給出單機。
func (h *Handler) Take(c *gin.Context) {
	if t := c.Query("type"); t != "" && t != mediaType {
		c.Status(http.StatusUnsupportedMediaType)
		return
	}
	var image []byte
	cut, drawer := "partial; feed=true", "none"
	err := h.asPrinter(c, func(ctx context.Context, q *dbgen.Queries, p dbgen.LockPrinterByTokenRow) error {
		job, err := next(ctx, q, p.ID)
		if errors.Is(err, errNoJob) {
			return nil
		}
		if err != nil {
			return err
		}
		// 詢問之後可能剛取消代印或換了工作。給它別的工作，回報時的編號就會對不起來。
		if want := c.Query("token"); want != "" && want != job.ID.String() {
			return nil
		}
		if job.OpenDrawer {
			drawer = "start" // 印之前就開，不用等印完
		}
		if job.Content == nil {
			cut = "none"
			if image, err = ticket.Blank(); err != nil {
				return err
			}
			// 取走就算完成，不等回報：再給一次會多開一次錢櫃。
			if _, err := q.FinishPrintJob(ctx, dbgen.FinishPrintJobParams{ID: job.ID, PrinterID: job.PrinterID, State: dbgen.PrintJobStatePrinted}); err != nil {
				return fmt.Errorf("完成開錢櫃的工作失敗：%w", err)
			}
			return nil
		}
		var t ticket.Ticket
		if err := json.Unmarshal(job.Content, &t); err != nil {
			return fmt.Errorf("列印工作 %s 的內容不正確：%w", job.ID, err)
		}
		if image, err = t.PNG(number(job.ID)); err != nil {
			return fmt.Errorf("畫出列印工作 %s 失敗：%w", job.ID, err)
		}
		if err := q.TakePrintJob(ctx, dbgen.TakePrintJobParams{ID: job.ID, PrinterID: p.ID}); err != nil {
			return fmt.Errorf("標記列印工作失敗：%w", err)
		}
		return nil
	})
	if err != nil {
		apierr.Write(c, h.logger, err)
		return
	}
	if image == nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("X-Star-Cut", cut)
	c.Header("X-Star-CashDrawer", drawer)
	c.Header("X-Star-ImageDitherPattern", "none")
	c.Data(http.StatusOK, mediaType, image)
}

// Confirm 記下出單機回報的結果。收不到回應時它會重送，所以重複回報也算成功。
func (h *Handler) Confirm(c *gin.Context) {
	code := c.Query("code")
	err := h.asPrinter(c, func(ctx context.Context, q *dbgen.Queries, p dbgen.LockPrinterByTokenRow) error {
		state := outcome(code)
		if state == "" {
			h.logger.WarnContext(ctx, "print job not finished, will be offered again", "printer", p.ID, "code", code)
			return nil
		}
		id, err := uuid.Parse(c.Query("token"))
		if err != nil {
			// 較舊的韌體不會帶編號。工作依順序給，印完的就是排在最前面的那一件。
			job, err := next(ctx, q, p.ID)
			if errors.Is(err, errNoJob) {
				return nil
			}
			if err != nil {
				return err
			}
			if job.State != dbgen.PrintJobStateTaken {
				return nil // 還沒取走，這次回報的是剛才開錢櫃的工作
			}
			id = job.ID
		}
		done, err := q.FinishPrintJob(ctx, dbgen.FinishPrintJobParams{ID: id, PrinterID: p.ID, State: state})
		if err != nil {
			return fmt.Errorf("完成列印工作失敗：%w", err)
		}
		if done > 0 && state == dbgen.PrintJobStateFailed {
			h.logger.ErrorContext(ctx, "printer rejected a print job", "printer", p.ID, "job", id, "code", code)
		}
		return nil
	})
	if err != nil {
		apierr.Write(c, h.logger, err)
		return
	}
	c.Status(http.StatusOK)
}

// next 是這一台接下來要印的工作，沒有時回傳 errNoJob。
func next(ctx context.Context, q *dbgen.Queries, printerID uuid.UUID) (dbgen.NextPrintJobRow, error) {
	job, err := q.NextPrintJob(ctx, printerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return job, errNoJob
	}
	if err != nil {
		return job, fmt.Errorf("查詢列印工作失敗：%w", err)
	}
	return job, nil
}

// asPrinter 由網址裡的憑證找出出單機，並鎖住它：同一台的請求一個一個處理。
func (h *Handler) asPrinter(c *gin.Context, fn func(ctx context.Context, q *dbgen.Queries, p dbgen.LockPrinterByTokenRow) error) error {
	unknown := apierr.Unauthorized("printer is not registered")
	brandID, hash, err := token.Parse(c.Param("token"))
	if err != nil {
		return unknown
	}
	ctx := c.Request.Context()
	return database.InBrand(ctx, h.db, brandID, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		p, err := q.LockPrinterByToken(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return unknown
		}
		if err != nil {
			return fmt.Errorf("查詢出單機失敗：%w", err)
		}
		return fn(ctx, q, p)
	})
}

// number 是印在單子上的編號：ID 的最後 6 碼，是亂數，同一天的單子幾乎不會相同。
func number(id uuid.UUID) string {
	s := id.String()
	return strings.ToUpper(s[len(s)-6:])
}

// statusOf 取出狀態代碼，例如 "410%20OutOfPaper" 是 410。
// https://star-m.jp/products/s_print/sdk/StarCloudPRNT/manual/en/protocol-reference/common-spec-reference/printer-status-code/index.html
func statusOf(raw string) string {
	if plain, err := url.PathUnescape(raw); err == nil {
		raw = plain
	}
	code, _, _ := strings.Cut(strings.TrimSpace(raw), " ")
	return code
}

// problem 把出單機回報的狀態換成要告訴店員的問題，可以正常列印時是 nil。
func problem(raw string) *dbgen.PrinterProblem {
	p := dbgen.PrinterProblemError
	switch code := statusOf(raw); {
	case strings.HasPrefix(code, "2"):
		return nil
	case code == "410":
		p = dbgen.PrinterProblemPaperOut
	case code == "420":
		p = dbgen.PrinterProblemCoverOpen
	}
	return &p
}

// outcome 是回報的結果。空字串代表還沒有結果，例如下載逾時，之後再給一次。
func outcome(raw string) dbgen.PrintJobState {
	switch code := statusOf(raw); {
	case code == "OK", strings.HasPrefix(code, "2"): // 文件裡兩種寫法都有
		return dbgen.PrintJobStatePrinted
	case code == "510", code == "511", code == "512", code == "521":
		// 出單機看不懂或放不下這張圖片，再給幾次都一樣，留著只會擋住後面的工作。
		return dbgen.PrintJobStateFailed
	default:
		return ""
	}
}

func deref(p *dbgen.PrinterProblem) dbgen.PrinterProblem {
	if p == nil {
		return ""
	}
	return *p
}
