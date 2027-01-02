-- 離線收銀（ADR-0009）。

-- name: ClearOfflineRegister :one
-- 取消門市目前的離線收銀機，回傳原本是哪一台；沒有指定時查不到。
UPDATE devices SET offline_register = false WHERE location_id = @location_id AND offline_register
RETURNING id;

-- name: SetOfflineRegister :one
UPDATE devices SET offline_register = true WHERE id = @id AND location_id = @location_id AND revoked_at IS NULL
RETURNING name;

-- name: ListOpenVisits :many
-- 還在用餐的來客，給離線收銀機存起來。split：拆過帳，離線時不能替整桌結帳。
SELECT v.id, v.party_size, v.seated_at, v.service_charge_percent, v.discount_name, v.discount_percent, v.discount_amount,
       visit_paid(v.brand_id, v.id)::boolean AS paid,
       EXISTS (SELECT 1 FROM bill_shares s WHERE s.brand_id = v.brand_id AND s.visit_id = v.id AND s.removed_at IS NULL) AS split
FROM visits v WHERE v.location_id = @location_id AND v.left_at IS NULL
ORDER BY v.seated_at, v.id;

-- name: ListOpenOrders :many
-- 還在用餐的來客點的，以及還沒結帳的外帶。
SELECT o.id, o.number, o.visit_id, o.customer_name, o.created_at, o.discount_name, o.discount_percent, o.discount_amount
FROM orders o WHERE o.id IN (
    SELECT i.id FROM orders i JOIN visits v ON v.brand_id = i.brand_id AND v.id = i.visit_id
    WHERE v.location_id = @location_id AND v.left_at IS NULL
    UNION ALL
    SELECT i.id FROM orders i WHERE i.location_id = @location_id AND i.unpaid_takeout
)
ORDER BY o.id;

-- name: ListOperatorNames :many
-- 能在這家門市的裝置上操作的人。離線時從裡面選自己。
SELECT DISTINCT m.display_name FROM members m
WHERE m.employee_number IS NOT NULL AND (m.role = 'admin' OR EXISTS (
    SELECT 1 FROM member_locations ml WHERE ml.brand_id = m.brand_id AND ml.member_id = m.id AND ml.location_id = @location_id
))
ORDER BY m.display_name;

-- name: GetLocation :one
SELECT * FROM locations WHERE id = @id;

-- name: FindOfflineRecord :one
SELECT issue FROM offline_records WHERE id = @id;

-- name: CreateOfflineRecord :exec
INSERT INTO offline_records (id, brand_id, location_id, kind, visit_id, order_id, operator, happened_at, total, issue, due, tables)
VALUES (@id, @brand_id, @location_id, @kind, @visit_id, @order_id, @operator, @happened_at, @total, @issue, @due, @tables);

-- name: ListTableNames :many
-- 也列出已經移除的：離線時還看得到、選得到。
SELECT name FROM dining_tables WHERE location_id = @location_id AND id = ANY(@ids::uuid[]) ORDER BY name;

-- name: FindOfflineItem :one
-- 離線時點的品項。平常點的要照平常的方式取消。
SELECT i.id, i.name, i.quantity, i.cancelled_quantity, o.id AS order_id, o.number, o.visit_id
FROM order_items i
JOIN orders o ON o.brand_id = i.brand_id AND o.id = i.order_id
JOIN offline_records r ON r.brand_id = o.brand_id AND r.id = o.id
WHERE i.id = @id AND i.set_item_id IS NULL AND o.location_id = @location_id;

-- name: CancelServedItem :exec
-- 補傳的品項一律算已上菜，所以從已上菜的份數裡扣掉。套餐裡的每一道一起取消。
UPDATE order_items SET served_quantity = served_quantity - @quantity, cancelled_quantity = cancelled_quantity + @quantity, version = version + 1
WHERE id = @id OR set_item_id = @id;

-- name: ServeWholeOrder :exec
-- 外帶已經拿走了，不要再出現在廚房。
UPDATE order_items SET served_quantity = quantity - cancelled_quantity, version = version + 1
WHERE order_id = @order_id AND served_quantity + cancelled_quantity < quantity;

-- name: CountUnconfirmed :one
SELECT count(*) FROM offline_records WHERE location_id = @location_id AND issue IS NOT NULL AND resolved_at IS NULL;

-- name: ListUnconfirmed :many
-- 對不上、還沒有人處理的。桌號用那一組目前或最後坐的，沒有桌子時用原本想坐的。
SELECT r.id, r.kind, r.issue::offline_issue AS issue, r.happened_at, r.operator, r.total, r.due, r.visit_id, o.number AS order_number, o.customer_name,
       (v.id IS NOT NULL AND v.left_at IS NULL)::boolean AS seated,
       COALESCE((
           SELECT array_agg(t.name ORDER BY t.name) FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = r.brand_id AND h.visit_id = r.visit_id
       ), (
           SELECT s.tables FROM offline_records s WHERE s.brand_id = r.brand_id AND s.id = r.visit_id
       ), '{}')::text[] AS table_names
FROM offline_records r
LEFT JOIN orders o ON o.brand_id = r.brand_id AND o.id = r.order_id
LEFT JOIN visits v ON v.brand_id = r.brand_id AND v.id = r.visit_id
WHERE r.location_id = @location_id AND r.issue IS NOT NULL AND r.resolved_at IS NULL
ORDER BY r.happened_at, r.id;

-- name: ResolveOfflineRecord :one
UPDATE offline_records SET resolved_at = now()
WHERE id = @id AND location_id = @location_id AND issue IS NOT NULL AND resolved_at IS NULL
RETURNING id;

-- name: GetOfflineRegister :one
-- missing：最後一次回報時還開著，之後就沒有消息，多半是斷網或當機。正常關掉螢幕的不算。
SELECT name, COALESCE(watching AND reported_at < now() - interval '60 seconds', false)::boolean AS missing
FROM devices WHERE location_id = @location_id AND offline_register;

-- name: RecordPractice :exec
UPDATE devices SET practiced_at = now() WHERE id = @id;
