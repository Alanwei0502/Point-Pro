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
-- 每個取餐時間有幾張：已經成立而沒有取消的、還在保留的，以及正在扣款的。excluding 是不要算進去的那一張。
SELECT t.pickup_at, count(*) AS orders FROM online_takeouts t
WHERE t.location_id = @location_id AND t.pickup_at > @now AND t.id <> @excluding AND t.cancelled_at IS NULL AND (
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
           SELECT 1 FROM line_payments p WHERE p.brand_id = t.brand_id AND p.takeout_id = t.id AND p.status = 'refunded'
       ) AS refunded,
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
UPDATE online_takeouts SET printed_at = now() WHERE id = @id AND printed_at IS NULL AND cancelled_at IS NULL RETURNING location_id, order_id;

-- name: GetPickup :one
-- cooked：沒有取消的都做完了。
SELECT o.awaiting_pickup, (t.cancelled_at IS NOT NULL)::boolean AS cancelled, (NOT EXISTS (
    SELECT 1 FROM order_items i
    WHERE i.brand_id = o.brand_id AND i.order_id = o.id AND i.served_quantity + i.cancelled_quantity < i.quantity
))::boolean AS cooked
FROM orders o
LEFT JOIN online_takeouts t ON t.brand_id = o.brand_id AND t.order_id = o.id
WHERE o.id = @id AND o.location_id = @location_id AND o.visit_id IS NULL;

-- name: SetPickedUp :exec
UPDATE orders SET awaiting_pickup = false WHERE id = @id;

-- name: ListShopLocations :many
-- 顧客看到的門市。線上外帶一律先付款，沒有 LINE Pay 就當作沒有開放。
SELECT l.slug, l.name, (l.takeout_enabled AND EXISTS (
    SELECT 1 FROM line_pay_accounts a WHERE a.brand_id = l.brand_id AND a.location_id = l.id AND a.removed_at IS NULL
))::boolean AS takeout
FROM locations l ORDER BY l.created_at, l.id;

-- name: FindOrderTakeout :one
-- 還有效的帳單最多一張，取消過的沒有。
SELECT t.id, o.number, (t.cancelled_at IS NOT NULL)::boolean AS cancelled, b.id AS bill_id
FROM online_takeouts t
JOIN orders o ON o.brand_id = t.brand_id AND o.id = t.order_id
LEFT JOIN bills b ON b.brand_id = t.brand_id AND b.order_id = t.order_id AND b.voided_at IS NULL
WHERE t.order_id = @order_id::uuid AND t.location_id = @location_id;

-- name: LockOrderItems :many
-- 上菜只鎖品項，不鎖門市。先鎖住才知道有沒有人正在上菜。
SELECT served_quantity FROM order_items WHERE order_id = @order_id ORDER BY id FOR UPDATE;

-- name: CancelTakeout :one
-- 後兩段只處理剛剛真的取消的那一張：WITH 裡的 UPDATE 一定會執行，
-- 不這樣寫，店長作廢一般外帶的帳單時也會清掉「還沒結帳」，訂單就從待出餐消失了。
-- 品項的版本加一：還停在舊畫面的廚房不能再上菜。
WITH cancelled AS (
    UPDATE online_takeouts SET cancelled_at = now(), cancel_reason = @reason
    WHERE online_takeouts.order_id = @order_id::uuid AND cancelled_at IS NULL
    RETURNING order_id, printed_at
), outdated AS (
    UPDATE order_items SET version = version + 1 WHERE order_items.order_id = (SELECT order_id FROM cancelled)
), closed AS (
    UPDATE orders SET awaiting_pickup = false, unpaid_takeout = false WHERE orders.id = (SELECT order_id FROM cancelled)
)
SELECT printed_at FROM cancelled;
