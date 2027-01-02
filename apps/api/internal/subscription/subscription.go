// Package subscription 處理品牌的訂閱方案與限制。付款、續訂與取消都由 Stripe 處理。
package subscription

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/stripe"
)

// locationLimits 是每個方案最多可以有幾家門市。
var locationLimits = map[dbgen.Plan]int{dbgen.PlanFree: 1, dbgen.PlanPro: 20}

// RequireLocationQuota 確認品牌還能再新增一家門市。要和新增門市用同一個交易，同時新增時才不會超過上限。
// 降回免費方案時，已經有的門市都可以繼續使用，只是不能再新增。
func RequireLocationQuota(ctx context.Context, tx pgx.Tx, brandID uuid.UUID) error {
	q := dbgen.New(tx)
	if err := q.LockBrand(ctx, brandID); err != nil {
		return fmt.Errorf("鎖定品牌失敗：%w", err)
	}
	current, err := get(ctx, q, brandID)
	if err != nil {
		return err
	}
	count, err := q.CountLocations(ctx)
	if err != nil {
		return fmt.Errorf("計算門市數量失敗：%w", err)
	}
	if int(count) >= locationLimits[current.Plan] {
		return apierr.Conflict("location_limit_reached", "the plan does not allow more locations")
	}
	return nil
}

// get 取得品牌的訂閱，沒有訂閱過就是免費方案。
func get(ctx context.Context, q *dbgen.Queries, brandID uuid.UUID) (dbgen.GetSubscriptionRow, error) {
	row, err := q.GetSubscription(ctx, brandID)
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.GetSubscriptionRow{Plan: dbgen.PlanFree}, nil
	}
	if err != nil {
		return row, fmt.Errorf("查詢訂閱失敗：%w", err)
	}
	return row, nil
}

// Handler 處理訂閱的 API 與 Stripe 的通知。
type Handler struct {
	db      database.Beginner
	stripe  *stripe.Client
	siteURL url.URL
	logger  *slog.Logger
}

// NewHandler 建立 Handler。
func NewHandler(db database.Beginner, client *stripe.Client, siteURL url.URL, logger *slog.Logger) *Handler {
	return &Handler{db: db, stripe: client, siteURL: siteURL, logger: logger}
}

// GetSubscription 回傳品牌目前的方案與用量。
func (h *Handler) GetSubscription(ctx context.Context, req apigen.GetSubscriptionRequestObject) (apigen.GetSubscriptionResponseObject, error) {
	var res apigen.GetSubscription200JSONResponse
	err := access.InBrand(ctx, h.db, req.Brand, func(tx pgx.Tx, m access.Member) error {
		if err := m.RequireAdmin(); err != nil {
			return err
		}
		q := dbgen.New(tx)
		current, err := get(ctx, q, m.BrandID)
		if err != nil {
			return err
		}
		count, err := q.CountLocations(ctx)
		if err != nil {
			return fmt.Errorf("計算門市數量失敗：%w", err)
		}
		res = apigen.GetSubscription200JSONResponse{
			Plan: apigen.Plan(current.Plan), Locations: int(count), LocationLimit: locationLimits[current.Plan],
			ProLocationLimit: locationLimits[dbgen.PlanPro], PaymentFailed: current.PaymentFailed,
			RenewsAt: current.RenewsAt, EndsAt: current.EndsAt, Manageable: current.CustomerID != "",
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// StartSubscription 建立 Stripe 的付款頁。
func (h *Handler) StartSubscription(ctx context.Context, req apigen.StartSubscriptionRequestObject) (apigen.StartSubscriptionResponseObject, error) {
	m, customer, err := h.customer(ctx, req.Brand)
	if err != nil {
		return nil, err
	}
	if m.Suspended {
		return nil, database.ErrBrandSuspended
	}
	if customer == "" {
		if customer, err = h.stripe.CreateCustomer(ctx, m.BrandID.String(), m.BrandName); err != nil {
			return nil, err
		}
		err := database.InBrand(ctx, h.db, m.BrandID, func(tx pgx.Tx) error {
			return dbgen.New(tx).CreateSubscriptionCustomer(ctx, dbgen.CreateSubscriptionCustomerParams{BrandID: m.BrandID, CustomerID: customer})
		})
		if err != nil {
			return nil, fmt.Errorf("儲存 Stripe 客戶失敗：%w", err)
		}
	}
	// 直接問 Stripe：通知可能還沒到，這時候再訂閱一次就會重複收費。
	plan, err := h.sync(ctx, customer)
	if err != nil {
		return nil, err
	}
	if plan == dbgen.PlanPro {
		return nil, apierr.Conflict("already_subscribed", "the brand already has a subscription")
	}
	page := h.page(req.Brand)
	checkout, err := h.stripe.CheckoutURL(ctx, customer, page+"?subscribed=1", page)
	if err != nil {
		return nil, err
	}
	return apigen.StartSubscription201JSONResponse{Url: checkout}, nil
}

// ManageSubscription 建立 Stripe 的管理頁。停用的品牌也可以使用，才能取消訂閱。
func (h *Handler) ManageSubscription(ctx context.Context, req apigen.ManageSubscriptionRequestObject) (apigen.ManageSubscriptionResponseObject, error) {
	_, customer, err := h.customer(ctx, req.Brand)
	if err != nil {
		return nil, err
	}
	if customer == "" {
		return nil, apierr.Conflict("not_subscribed", "the brand has never had a subscription")
	}
	portal, err := h.stripe.PortalURL(ctx, customer, h.page(req.Brand))
	if err != nil {
		return nil, err
	}
	return apigen.ManageSubscription201JSONResponse{Url: portal}, nil
}

// customer 確認登入的人是管理者，並回傳品牌在 Stripe 的客戶編號；還沒有時是空字串。
func (h *Handler) customer(ctx context.Context, brand string) (m access.Member, customer string, err error) {
	err = access.InBrand(ctx, h.db, brand, func(tx pgx.Tx, member access.Member) error {
		if err := member.RequireAdmin(); err != nil {
			return err
		}
		current, err := get(ctx, dbgen.New(tx), member.BrandID)
		m, customer = member, current.CustomerID
		return err
	})
	return m, customer, err
}

func (h *Handler) page(brand string) string {
	page := h.siteURL
	page.Host = "app." + page.Host
	page.Path = "/" + brand + "/plan"
	return page.String()
}

const maxEventBytes = 1 << 20

// Webhook 接收 Stripe 的通知。
//
// 通知可能重複、延遲或不照順序，所以只當作「這個客戶有變動」的提醒，內容一律重新向 Stripe 查詢。
// 處理失敗時回 500，Stripe 會在三天內重送。
func (h *Handler) Webhook(c *gin.Context) {
	payload, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxEventBytes))
	if err != nil {
		apierr.Write(c, h.logger, &apierr.Error{Status: http.StatusBadRequest, Code: "invalid_request", Message: "cannot read the body"})
		return
	}
	event, err := h.stripe.ParseEvent(payload, c.GetHeader("Stripe-Signature"), time.Now())
	if errors.Is(err, stripe.ErrSignature) {
		apierr.Write(c, h.logger, &apierr.Error{Status: http.StatusBadRequest, Code: "invalid_signature", Message: "invalid signature"})
		return
	}
	if err == nil && strings.HasPrefix(event.Type, "customer.subscription.") {
		_, err = h.sync(c.Request.Context(), event.Data.Object.Customer)
	}
	if err != nil {
		apierr.Write(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// sync 向 Stripe 查詢客戶目前的訂閱並存下來。
//
// 同時有兩個 sync 時，只留下比較晚開始查詢的結果：每次變動都會有一個在它之後開始的 sync，
// 所以最晚開始的一定看得到最新的狀態。
func (h *Handler) sync(ctx context.Context, customer string) (dbgen.Plan, error) {
	var params dbgen.SaveSubscriptionParams
	err := pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
		startedAt, err := dbgen.New(tx).DatabaseTime(ctx)
		params.CheckedAt = startedAt
		return err
	})
	if err != nil {
		return "", fmt.Errorf("查詢資料庫時間失敗：%w", err)
	}
	list, err := h.stripe.Subscriptions(ctx, customer)
	if err != nil {
		return "", err
	}
	current := summarize(list)
	params.CustomerID, params.Plan, params.PaymentFailed = customer, current.plan, current.paymentFailed
	params.RenewsAt, params.EndsAt = current.renewsAt, current.endsAt

	var found bool
	err = pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) (err error) {
		found, err = dbgen.New(tx).SaveSubscription(ctx, params)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("儲存訂閱失敗：%w", err)
	}
	if !found {
		h.logger.WarnContext(ctx, "stripe customer has no brand", "customer", customer)
	}
	return current.plan, nil
}

type state struct {
	plan             dbgen.Plan
	paymentFailed    bool
	renewsAt, endsAt *time.Time
}

// summarize 把客戶的所有訂閱換算成一個方案。
// 正常只會有一筆有效的訂閱；萬一有多筆，採用最晚到期的。
func summarize(list []stripe.Subscription) state {
	out, latest := state{plan: dbgen.PlanFree}, int64(-1)
	for _, s := range list {
		// past_due 是續訂扣款失敗、Stripe 還在重試，先不中斷服務；重試都失敗後會變成 canceled 或 unpaid。
		if (s.Status != "active" && s.Status != "trialing" && s.Status != "past_due") || s.PeriodEnd() <= latest {
			continue
		}
		latest = s.PeriodEnd()
		out = state{plan: dbgen.PlanPro, paymentFailed: s.Status == "past_due"}
		switch {
		case s.CancelAt != 0:
			out.endsAt = unix(s.CancelAt)
		case s.CancelAtPeriodEnd:
			out.endsAt = unix(latest)
		default:
			out.renewsAt = unix(latest)
		}
	}
	return out
}

func unix(seconds int64) *time.Time {
	if seconds == 0 {
		return nil
	}
	t := time.Unix(seconds, 0).UTC()
	return &t
}
