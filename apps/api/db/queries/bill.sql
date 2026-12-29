-- name: GetPaymentState :one
-- paid：有有效的帳單。confirming：LINE Pay 正在扣款，結果還不知道。
SELECT EXISTS (
    SELECT 1 FROM bills
    WHERE voided_at IS NULL AND (visit_id = sqlc.narg(visit_id)::uuid OR order_id = sqlc.narg(order_id)::uuid)
) AS paid, EXISTS (
    SELECT 1 FROM line_payments
    WHERE status = 'confirming' AND (visit_id = sqlc.narg(visit_id)::uuid OR order_id = sqlc.narg(order_id)::uuid)
) AS confirming;

-- name: CreateBill :one
WITH paid_takeout AS (
    UPDATE orders SET unpaid_takeout = false WHERE id = @order_id
)
INSERT INTO bills (brand_id, location_id, visit_id, order_id, total, method, cashier)
VALUES (@brand_id, @location_id, @visit_id, @order_id, @total, @method, @cashier)
RETURNING id;

-- name: ListBills :many
SELECT b.id, b.visit_id, b.total, b.method, b.cashier, b.paid_at, b.voided_at,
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
WHERE b.location_id = @location_id AND b.paid_at >= @from_time AND b.paid_at < @until_time
ORDER BY b.paid_at DESC, b.id DESC;

-- name: VoidBill :one
WITH voided AS (
    UPDATE bills SET voided_at = now()
    WHERE bills.id = @id AND bills.location_id = @location_id AND voided_at IS NULL
    RETURNING total, order_id
), unpaid_takeout AS (
    UPDATE orders SET unpaid_takeout = true WHERE id = (SELECT order_id FROM voided)
)
SELECT total FROM voided;
