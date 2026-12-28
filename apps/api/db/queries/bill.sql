-- name: HasLiveBill :one
SELECT EXISTS (
    SELECT 1 FROM bills
    WHERE voided_at IS NULL AND (visit_id = sqlc.narg(visit_id)::uuid OR order_id = sqlc.narg(order_id)::uuid)
);

-- name: CreateBill :one
INSERT INTO bills (brand_id, location_id, visit_id, order_id, total, method, cashier)
VALUES (@brand_id, @location_id, @visit_id, @order_id, @total, @method, @cashier)
RETURNING id;

-- name: ListBills :many
SELECT b.id, b.total, b.method, b.cashier, b.paid_at, b.voided_at, o.number AS order_number, o.customer_name,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = b.brand_id AND h.visit_id = b.visit_id
           ORDER BY t.name
       )::text[] AS table_names
FROM bills b
LEFT JOIN orders o ON o.brand_id = b.brand_id AND o.id = b.order_id
WHERE b.location_id = @location_id AND b.paid_at >= @from_time AND b.paid_at < @until_time
ORDER BY b.paid_at DESC, b.id DESC;

-- name: VoidBill :one
UPDATE bills SET voided_at = now()
WHERE id = @id AND location_id = @location_id AND voided_at IS NULL
RETURNING total;
