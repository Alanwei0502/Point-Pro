-- name: SetTakeoutSetting :exec
UPDATE locations
SET takeout_enabled = @enabled, takeout_lead_minutes = @lead_minutes, takeout_per_time = @per_time, updated_at = now()
WHERE id = @id;

-- name: FindOnlineTakeout :one
SELECT * FROM online_takeouts WHERE token_hash = @token_hash;

-- name: CreateOnlineTakeout :exec
INSERT INTO online_takeouts (brand_id, location_id, token_hash, name, phone, pickup_at, start_at, hold_until, request, quote, total)
VALUES (@brand_id, @location_id, @token_hash, @name, @phone, @pickup_at, @start_at, @hold_until, @request, @quote, @total);

-- name: CountTakeouts :many
-- 每個取餐時間有幾張：已經成立的、還在保留的，以及正在扣款的。excluding 是不要算進去的那一張。
SELECT t.pickup_at, count(*) AS orders FROM online_takeouts t
WHERE t.location_id = @location_id AND t.pickup_at > @now AND t.id <> @excluding AND (
    t.order_id IS NOT NULL OR t.hold_until > @now OR EXISTS (
        SELECT 1 FROM line_payments p WHERE p.brand_id = t.brand_id AND p.takeout_id = t.id AND p.status = 'confirming'
    )
)
GROUP BY t.pickup_at;

-- name: GetOnlineTakeout :one
SELECT sqlc.embed(t), sqlc.embed(l), EXISTS (
    SELECT 1 FROM line_payments p WHERE p.brand_id = t.brand_id AND p.takeout_id = t.id AND p.status = 'confirming'
) AS confirming
FROM online_takeouts t
JOIN locations l ON l.brand_id = t.brand_id AND l.id = t.location_id
WHERE t.id = @id;

-- name: GetOnlineTakeoutByToken :one
-- 顧客送出後拿到的連結，或從 LINE Pay 回來的付款連結：在 LINE 裡付款的人可能換了瀏覽器，只有後者。
SELECT sqlc.embed(t), l.slug AS location_slug, l.name AS location_name, l.timezone, b.slug AS brand_slug, b.name AS brand_name,
       (b.suspended_at IS NOT NULL)::boolean AS suspended, o.number, COALESCE(o.awaiting_pickup, false)::boolean AS awaiting_pickup,
       (t.order_id IS NOT NULL AND NOT EXISTS (
           SELECT 1 FROM order_items i
           WHERE i.brand_id = t.brand_id AND i.order_id = t.order_id AND i.served_quantity + i.cancelled_quantity < i.quantity
       ))::boolean AS cooked,
       EXISTS (
           SELECT 1 FROM line_payments p WHERE p.brand_id = t.brand_id AND p.takeout_id = t.id AND p.status = 'confirming'
       ) AS confirming
FROM online_takeouts t
JOIN locations l ON l.brand_id = t.brand_id AND l.id = t.location_id
JOIN brands b ON b.id = t.brand_id
LEFT JOIN orders o ON o.brand_id = t.brand_id AND o.id = t.order_id
WHERE t.token_hash = @token_hash OR t.id = (SELECT p.takeout_id FROM line_payments p WHERE p.token_hash = @token_hash);

-- name: SetTakeoutQuote :exec
UPDATE online_takeouts SET quote = @quote WHERE id = @id;

-- name: SetTakeoutOrder :exec
WITH waiting AS (
    UPDATE orders SET awaiting_pickup = true WHERE orders.id = @order_id::uuid
)
UPDATE online_takeouts SET order_id = @order_id::uuid WHERE online_takeouts.id = @id;

-- name: TakeoutsToPrint :many
SELECT brand_id::uuid AS brand_id, id::uuid AS id FROM takeouts_to_print(@at);

-- name: ClaimTakeoutPrint :one
-- 同時有好幾個程式在跑時，只有一個拿得到，不會印兩張。
UPDATE online_takeouts SET printed_at = now() WHERE id = @id AND printed_at IS NULL RETURNING location_id, order_id;

-- name: GetPickup :one
-- cooked：沒有取消的都做完了。
SELECT o.awaiting_pickup, (NOT EXISTS (
    SELECT 1 FROM order_items i
    WHERE i.brand_id = o.brand_id AND i.order_id = o.id AND i.served_quantity + i.cancelled_quantity < i.quantity
))::boolean AS cooked
FROM orders o
JOIN online_takeouts t ON t.brand_id = o.brand_id AND t.order_id = o.id
WHERE o.id = @id AND o.location_id = @location_id;

-- name: SetPickedUp :exec
UPDATE orders SET awaiting_pickup = false WHERE id = @id;

-- name: ListShopLocations :many
-- 顧客看到的門市。線上外帶一律先付款，沒有 LINE Pay 就當作沒有開放。
SELECT l.slug, l.name, (l.takeout_enabled AND EXISTS (
    SELECT 1 FROM line_pay_accounts a WHERE a.brand_id = l.brand_id AND a.location_id = l.id AND a.removed_at IS NULL
))::boolean AS takeout
FROM locations l ORDER BY l.created_at, l.id;
