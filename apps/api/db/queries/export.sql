-- name: GetExportPeriod :one
SELECT LEAST(now(), (SELECT min(b.sold_at) FROM bills b), (SELECT min(o.created_at) FROM orders o), (SELECT min(a.created_at) FROM audit_logs a))::timestamptz AS first_at,
       GREATEST(now(), (SELECT max(b.sold_at) FROM bills b), (SELECT max(o.created_at) FROM orders o), (SELECT max(a.created_at) FROM audit_logs a))::timestamptz AS last_at;

-- name: ListExportOrderItems :many
SELECT o.id AS order_id, o.visit_id, o.number, o.customer_name, o.placed_by, o.created_at,
       i.name, i.options, i.unit_price, i.quantity, i.served_quantity, i.cancelled_quantity, i.note, s.name AS set_name,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = o.brand_id AND h.visit_id = o.visit_id
           ORDER BY t.name
       )::text[] AS table_names
FROM orders o
JOIN order_items i ON i.brand_id = o.brand_id AND i.order_id = o.id
LEFT JOIN order_items s ON s.brand_id = i.brand_id AND s.id = i.set_item_id
WHERE o.location_id = @location_id AND o.created_at >= @from_time AND o.created_at < @until_time
ORDER BY o.created_at, o.id, COALESCE(i.set_item_id, i.id), i.set_item_id NULLS FIRST, i.id;

-- name: ListExportLinePayments :many
SELECT p.location_id, p.transaction_id, p.total, p.status, p.cashier, p.created_at, p.updated_at,
       p.visit_id, p.order_id, t.order_id AS takeout_order_id
FROM line_payments p
LEFT JOIN online_takeouts t ON t.brand_id = p.brand_id AND t.id = p.takeout_id
ORDER BY p.created_at, p.id;

-- name: ListExportCashCounts :many
SELECT * FROM cash_counts ORDER BY counted_at, id;

-- name: ListExportReservations :many
SELECT r.location_id, r.status, r.starts_at, r.party_size, r.guest_name, r.guest_phone, r.guest_email, r.note, r.created_at,
       (SELECT v.id FROM visits v WHERE v.brand_id = r.brand_id AND v.reservation_id = r.id ORDER BY v.id LIMIT 1) AS visit_id,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = r.brand_id AND h.reservation_id = r.id
           ORDER BY t.name
       )::text[] AS table_names
FROM reservations r
ORDER BY r.starts_at, r.id;

-- name: ListExportTakeouts :many
SELECT t.location_id, t.pickup_at, t.name, t.phone, t.total, t.cancel_reason, t.created_at, t.order_id, o.number,
       (t.cancelled_at IS NOT NULL)::boolean AS cancelled,
       COALESCE(o.awaiting_pickup, false)::boolean AS awaiting_pickup,
       (t.hold_until > now())::boolean AS held
FROM online_takeouts t
LEFT JOIN orders o ON o.brand_id = t.brand_id AND o.id = t.order_id
ORDER BY t.pickup_at, t.id;

-- name: ListExportWaitlist :many
SELECT location_id, number, party_size, guest_name, guest_phone, created_at, called_at, closed_at, visit_id
FROM waitlist_entries
ORDER BY created_at, id;

-- name: ListExportMembers :many
SELECT m.display_name, m.role, m.employee_number, m.created_at,
       ARRAY(
           SELECT l.name FROM member_locations ml
           JOIN locations l ON l.brand_id = ml.brand_id AND l.id = ml.location_id
           WHERE ml.brand_id = m.brand_id AND ml.member_id = m.id
           ORDER BY l.name
       )::text[] AS location_names
FROM members m
ORDER BY m.role, m.display_name, m.id;

-- name: ListExportSettings :many
SELECT h.location_id, 1::integer AS kind_order, '營業時間'::text AS kind, ((h.weekday + 6) % 7)::integer AS place,
       ('星期' || substr('日一二三四五六', h.weekday + 1, 1))::text AS name,
       (to_char(h.opens_at, 'HH24:MI') || ' 到 ' || to_char(h.closes_at, 'HH24:MI'))::text AS value
FROM opening_hours h
UNION ALL
SELECT t.location_id, 2, '桌位', 0, t.name, t.capacity || ' 人' FROM dining_tables t WHERE t.archived_at IS NULL
UNION ALL
SELECT d.location_id, 3, '折扣', 0, d.name, COALESCE('減 ' || d.percent || '%', '減 ' || d.amount || ' 元') FROM discounts d WHERE d.removed_at IS NULL
UNION ALL
SELECT c.location_id, 4, '自訂付款方式', 0, c.name, '' FROM custom_payment_methods c WHERE c.removed_at IS NULL
UNION ALL
SELECT p.location_id, 5, '出單機', 0, p.name, '' FROM printers p WHERE p.revoked_at IS NULL
UNION ALL
SELECT sp.location_id, 6, '出餐區的出單機', 0, COALESCE(s.name, '不分區'), p.name
FROM station_printers sp
JOIN printers p ON p.brand_id = sp.brand_id AND p.id = sp.printer_id
LEFT JOIN stations s ON s.brand_id = sp.brand_id AND s.id = sp.station_id
UNION ALL
SELECT a.location_id, 7, '供應狀態', 0, i.name, CASE a.availability WHEN 'sold_out' THEN '售完' ELSE '不供應' END
FROM location_menu_items a
JOIN menu_items i ON i.brand_id = a.brand_id AND i.id = a.menu_item_id
WHERE a.availability <> 'available'
ORDER BY kind_order, place, name, value;

-- name: ListExportAuditLogs :many
SELECT actor_name, action, detail, created_at FROM audit_logs
WHERE created_at >= @from_time AND created_at < @until_time
ORDER BY created_at, id;
