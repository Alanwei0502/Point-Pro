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
