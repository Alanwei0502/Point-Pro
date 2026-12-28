-- name: GetSubscription :one
SELECT customer_id, plan, payment_failed, renews_at, ends_at FROM subscriptions WHERE brand_id = @brand_id;

-- name: CountLocations :one
SELECT count(*)::integer FROM locations;

-- name: CreateSubscriptionCustomer :exec
-- 兩個人同時按下訂閱時，Stripe 的 Idempotency-Key 讓兩邊拿到同一個客戶。
INSERT INTO subscriptions (brand_id, customer_id) VALUES (@brand_id, @customer_id)
ON CONFLICT (brand_id) DO NOTHING;

-- name: DatabaseTime :one
SELECT clock_timestamp()::timestamptz;

-- name: SaveSubscription :one
-- 要在沒有設定品牌的情況下執行，見 migration 的說明。
SELECT save_subscription(
    @customer_id::text, @plan::plan, @payment_failed::boolean,
    sqlc.narg('renews_at')::timestamptz, sqlc.narg('ends_at')::timestamptz, @checked_at::timestamptz
)::boolean AS found;
