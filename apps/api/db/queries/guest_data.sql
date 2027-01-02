-- name: ListGuestReservations :many
-- active：還沒結束的訂位，或入座後還沒離席。
SELECT l.name AS location_name, l.timezone, r.starts_at, r.guest_name, r.guest_phone, r.guest_email, r.note,
       ((r.status = 'confirmed' AND r.ends_at > @now) OR EXISTS (
           SELECT 1 FROM visits v WHERE v.brand_id = r.brand_id AND v.reservation_id = r.id AND v.left_at IS NULL
       ))::boolean AS active
FROM reservations r
JOIN locations l ON l.brand_id = r.brand_id AND l.id = r.location_id
WHERE r.guest_phone_key = @phone_key::text AND r.guest_phone_key <> '';

-- name: ListGuestTakeouts :many
-- active：還在保留取餐時間、還沒取餐，或扣款與退款的結果還沒確定。
SELECT l.name AS location_name, l.timezone, t.pickup_at, t.name, t.phone, o.number,
       ((t.cancelled_at IS NULL AND CASE WHEN t.order_id IS NULL THEN t.hold_until > @now ELSE o.awaiting_pickup END) OR EXISTS (
           SELECT 1 FROM line_payments p
           WHERE p.brand_id = t.brand_id AND p.takeout_id = t.id AND p.status IN ('confirming', 'refunding')
       ))::boolean AS active
FROM online_takeouts t
JOIN locations l ON l.brand_id = t.brand_id AND l.id = t.location_id
LEFT JOIN orders o ON o.brand_id = t.brand_id AND o.id = t.order_id
WHERE t.phone_key = @phone_key::text AND t.phone_key <> '';

-- name: LockGuestReservations :exec
SELECT id FROM reservations WHERE guest_phone_key = @phone_key::text AND guest_phone_key <> '' ORDER BY id FOR UPDATE;

-- name: LockGuestTakeouts :exec
SELECT id FROM online_takeouts WHERE phone_key = @phone_key::text AND phone_key <> '' ORDER BY id FOR UPDATE;

-- name: EraseGuestReservations :execrows
UPDATE reservations
SET guest_name = '', guest_phone = '', guest_email = NULL, note = '', anonymized_at = now(), updated_at = now()
WHERE guest_phone_key = @phone_key::text AND guest_phone_key <> '';

-- name: EraseGuestTakeouts :one
-- request 與 quote 也有顧客寫的餐點備註。成立訂單之後就用不到了；沒付款的清空之後，也不會再成立。
WITH erased AS (
    UPDATE online_takeouts SET name = '', phone = '', cancel_reason = '', request = '[]', quote = '[]'
    WHERE phone_key = @phone_key::text AND phone_key <> ''
    RETURNING order_id
), unnamed AS (
    UPDATE orders SET customer_name = '' WHERE orders.id IN (SELECT order_id FROM erased)
), uncommented AS (
    UPDATE order_items SET note = '' WHERE order_items.order_id IN (SELECT order_id FROM erased) AND note <> ''
)
SELECT count(*) FROM erased;

-- name: EraseCancelReasons :exec
-- 操作紀錄另外存了一份取消原因。要在 EraseGuestTakeouts 之後執行，它靠清空的電話找到是哪幾張。
SELECT erase_cancel_reasons();
