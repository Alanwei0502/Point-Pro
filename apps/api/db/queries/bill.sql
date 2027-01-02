-- name: GetPaymentState :one
-- charged：有有效的帳單。open_shares：拆帳還沒付的份數。
-- 兩個都有就是付了一部分，只有 charged 就是付清。confirming：LINE Pay 正在扣款，結果還不知道。
SELECT EXISTS (
    SELECT 1 FROM bills
    WHERE voided_at IS NULL AND (visit_id = sqlc.narg(visit_id)::uuid OR order_id = sqlc.narg(order_id)::uuid)
) AS charged, (
    SELECT count(*) FROM bill_shares s
    WHERE s.visit_id = sqlc.narg(visit_id)::uuid AND s.removed_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM bills b WHERE b.share_id = s.id AND b.voided_at IS NULL)
) AS open_shares, EXISTS (
    SELECT 1 FROM line_payments
    WHERE status = 'confirming' AND (visit_id = sqlc.narg(visit_id)::uuid OR order_id = sqlc.narg(order_id)::uuid)
) AS confirming, EXISTS (
    SELECT 1 FROM online_takeouts WHERE order_id = sqlc.narg(order_id)::uuid AND cancelled_at IS NOT NULL
) AS cancelled;

-- name: CreateBill :one
-- 算在哪一天：補登時用填寫的時間，重新結帳時沿用最近作廢的那一張，其他是現在。
-- id：離線收銀補傳時由裝置產生。paid_at 要在鎖住門市之後記，原因見 00023_cash_counts.sql。
WITH paid_takeout AS (
    UPDATE orders SET unpaid_takeout = false WHERE id = @order_id
)
INSERT INTO bills (id, brand_id, location_id, visit_id, order_id, share_id, total, discount_name, discount, service_charge, method, method_name, cashier, paid_at, received_at, sold_at)
VALUES (COALESCE(sqlc.narg(id)::uuid, uuidv7()), @brand_id, @location_id, @visit_id, @order_id, @share_id, @total, @discount_name, @discount, @service_charge, @method, @method_name, @cashier, clock_timestamp(), sqlc.narg(received_at)::timestamptz, COALESCE(sqlc.narg(received_at)::timestamptz, (
    SELECT b.sold_at FROM bills b
    WHERE b.voided_at IS NOT NULL AND (b.visit_id = @visit_id OR b.order_id = @order_id)
    ORDER BY b.paid_at DESC LIMIT 1
), now()))
RETURNING id;

-- name: ListBills :many
SELECT b.id, b.visit_id, b.order_id, b.total, b.discount_name, b.discount, b.service_charge, b.method, b.method_name, b.cashier, b.paid_at, b.received_at, b.sold_at, b.voided_at,
       s.number AS share_number, s.parts AS share_parts,
       EXISTS (SELECT 1 FROM offline_records r WHERE r.brand_id = b.brand_id AND r.id = b.id) AS offline,
       COALESCE(p.status = 'refunding', false)::boolean AS refunding, o.number AS order_number, o.customer_name,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = b.brand_id AND h.visit_id = b.visit_id
           ORDER BY t.name
       )::text[] AS table_names
FROM bills b
LEFT JOIN orders o ON o.brand_id = b.brand_id AND o.id = b.order_id
LEFT JOIN line_payments p ON p.bill_id = b.id
LEFT JOIN bill_shares s ON s.brand_id = b.brand_id AND s.id = b.share_id
WHERE b.location_id = @location_id AND b.sold_at >= @from_time AND b.sold_at < @until_time
ORDER BY b.sold_at DESC, b.id DESC;

-- name: GetReceipt :one
-- 印在結帳明細上的內容。時間是實際收款的時間，用門市當地的。
SELECT b.visit_id, b.order_id, b.total, b.discount_name, b.discount, b.service_charge, b.method, b.method_name,
       b.share_id, s.number AS share_number, s.parts AS share_parts,
       COALESCE((SELECT sum(w.total) FROM bill_shares w WHERE w.brand_id = s.brand_id AND w.visit_id = s.visit_id AND w.removed_at IS NULL), 0)::integer AS table_total,
       (b.voided_at IS NOT NULL)::boolean AS voided, br.name AS brand_name, o.number AS order_number, o.customer_name,
       to_char(COALESCE(b.received_at, b.paid_at) AT TIME ZONE l.timezone, 'YYYY-MM-DD HH24:MI')::text AS local_time,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = b.brand_id AND h.visit_id = b.visit_id
           ORDER BY t.name
       )::text[] AS table_names
FROM bills b
JOIN locations l ON l.brand_id = b.brand_id AND l.id = b.location_id
JOIN brands br ON br.id = b.brand_id
LEFT JOIN orders o ON o.brand_id = b.brand_id AND o.id = b.order_id
LEFT JOIN bill_shares s ON s.brand_id = b.brand_id AND s.id = b.share_id
WHERE b.id = @id AND b.location_id = @location_id;

-- name: VoidBill :one
-- 要先用 LockLocation 鎖住門市，原因見 00023_cash_counts.sql。
WITH voided AS (
    UPDATE bills SET voided_at = clock_timestamp()
    WHERE bills.id = @id AND bills.location_id = @location_id AND voided_at IS NULL
    RETURNING total, order_id, method
), unpaid_takeout AS (
    -- 線上外帶作廢之後會退款，不會再收錢。
    UPDATE orders SET unpaid_takeout = true WHERE id = (SELECT order_id FROM voided)
      AND NOT EXISTS (SELECT 1 FROM online_takeouts t WHERE t.order_id = orders.id)
)
SELECT total, method, order_id FROM voided;

-- name: SumSalesByDay :many
-- 每一天、每種付款方式的實收。日期用門市當地的。
SELECT (sold_at AT TIME ZONE @time_zone::text)::date AS day, method, method_name, count(*) AS bill_count, sum(total)::bigint AS total,
       sum(service_charge)::bigint AS service_charge, sum(discount)::bigint AS discount
FROM bills
WHERE location_id = @location_id AND voided_at IS NULL AND sold_at >= @from_time AND sold_at < @until_time
GROUP BY day, method, method_name;

-- name: SumSales :one
SELECT COALESCE(sum(total), 0)::bigint FROM bills
WHERE location_id = @location_id AND voided_at IS NULL AND sold_at >= @from_time AND sold_at < @until_time;

-- name: ListTopItems :many
-- 改過名字的餐點算同一種，用最近一次售出時的名字。
-- 套餐算一種，裡面的每一道不另外列。
-- 拆帳的一桌有好幾張帳單，只在最早的那一張算一次。
SELECT (array_agg(i.name ORDER BY i.id DESC))[1]::text AS name,
       sum(i.quantity - i.cancelled_quantity)::bigint AS quantity,
       sum((i.quantity - i.cancelled_quantity) * i.unit_price)::bigint AS total
FROM bills b
JOIN orders o ON o.brand_id = b.brand_id AND (o.visit_id = b.visit_id OR o.id = b.order_id)
JOIN order_items i ON i.brand_id = o.brand_id AND i.order_id = o.id AND i.cancelled_quantity < i.quantity AND i.set_item_id IS NULL
WHERE b.location_id = @location_id AND b.voided_at IS NULL AND b.sold_at >= @from_time AND b.sold_at < @until_time
  AND NOT EXISTS (
      SELECT 1 FROM bills e
      WHERE e.brand_id = b.brand_id AND e.visit_id = b.visit_id AND e.voided_at IS NULL AND (e.sold_at, e.id) < (b.sold_at, b.id)
  )
GROUP BY i.menu_item_id
ORDER BY quantity DESC, total DESC, i.menu_item_id
LIMIT 10;

-- name: SetServiceCharge :exec
UPDATE locations SET service_charge_percent = @percent, updated_at = now() WHERE id = @id;

-- name: ListDiscounts :many
SELECT id, name, percent, amount FROM discounts WHERE location_id = @location_id AND removed_at IS NULL ORDER BY id;

-- name: GetDiscount :one
SELECT name, percent, amount FROM discounts WHERE id = @id AND location_id = @location_id AND removed_at IS NULL;

-- name: CreateDiscount :one
INSERT INTO discounts (brand_id, location_id, name, percent, amount)
VALUES (@brand_id, @location_id, @name, @percent, @amount)
RETURNING id;

-- name: RemoveDiscount :one
UPDATE discounts SET removed_at = now() WHERE id = @id AND location_id = @location_id AND removed_at IS NULL
RETURNING name;

-- name: SetVisitDiscount :exec
UPDATE visits SET discount_name = @name, discount_percent = @percent, discount_amount = @amount WHERE id = @id;

-- name: SetOrderDiscount :exec
UPDATE orders SET discount_name = @name, discount_percent = @percent, discount_amount = @amount WHERE id = @id;

-- name: ListCustomPaymentMethods :many
SELECT id, name FROM custom_payment_methods WHERE location_id = @location_id AND removed_at IS NULL ORDER BY id;

-- name: GetCustomPaymentMethod :one
SELECT name FROM custom_payment_methods WHERE id = @id AND location_id = @location_id AND removed_at IS NULL;

-- name: CreateCustomPaymentMethod :one
INSERT INTO custom_payment_methods (brand_id, location_id, name) VALUES (@brand_id, @location_id, @name)
RETURNING id;

-- name: RemoveCustomPaymentMethod :one
UPDATE custom_payment_methods SET removed_at = now() WHERE id = @id AND location_id = @location_id AND removed_at IS NULL
RETURNING name;

-- name: SetCashFloat :exec
UPDATE locations SET cash_float = @amount, updated_at = now() WHERE id = @id;

-- name: ListCashCounts :many
SELECT * FROM cash_counts WHERE location_id = @location_id ORDER BY counted_at DESC LIMIT 30;

-- name: GetLastCashCount :one
SELECT * FROM cash_counts WHERE location_id = @location_id AND replaced_at IS NULL ORDER BY counted_at DESC LIMIT 1;

-- name: SumCashSince :one
-- 真正收到與退還的現金，用收款與作廢的時間，不是帳單算在哪一天。
SELECT (COALESCE((
    SELECT sum(b.total) FROM bills b WHERE b.location_id = @location_id AND b.method = 'cash' AND b.paid_at >= @since
), 0) - COALESCE((
    SELECT sum(b.total) FROM bills b WHERE b.location_id = @location_id AND b.method = 'cash' AND b.voided_at >= @since
), 0))::bigint;

-- name: CreateCashCount :one
INSERT INTO cash_counts (brand_id, location_id, since, opening, received, counted, closing, counted_by)
VALUES (@brand_id, @location_id, @since, @opening, @received, @counted, @closing, @counted_by)
RETURNING id;

-- name: ReplaceCashCount :exec
UPDATE cash_counts SET replaced_at = now() WHERE id = @id;

-- name: SetCashCountNote :execrows
UPDATE cash_counts SET note = @note WHERE id = @id AND location_id = @location_id;
