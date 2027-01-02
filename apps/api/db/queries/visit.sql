-- name: ListOccupiedTables :many
-- 還在用餐的來客佔用的桌位。不看佔用時間：超過預計時間還沒離開，桌子一樣有人坐。
SELECT h.table_id, h.visit_id::uuid AS visit_id FROM table_holds h
JOIN visits v ON v.brand_id = h.brand_id AND v.id = h.visit_id
WHERE h.location_id = @location_id AND v.left_at IS NULL;

-- name: ListNextReservations :many
-- 每張桌子現在或接下來的訂位，不限今天：入座時要靠它決定桌子能坐到什麼時候，午夜後的訂位也算。
SELECT table_id, min(lower(period))::timestamptz AS starts_at FROM table_holds
WHERE location_id = @location_id AND reservation_id IS NOT NULL AND ends_at > @now::timestamptz
GROUP BY table_id;

-- name: ListActiveVisits :many
-- pending：還要上幾道，套餐算裡面的每一道。
-- charged：收過錢而且沒有作廢。charged 但沒有 paid，就是拆帳付了一部分。
SELECT v.id, v.party_size, v.seated_at, v.service_charge_percent, v.discount_name, v.discount_percent, v.discount_amount, COALESCE(r.guest_name, '')::text AS guest_name,
       COALESCE(sum(i.quantity - i.cancelled_quantity - i.served_quantity) FILTER (WHERE NOT i.is_set), 0)::integer AS pending,
       COALESCE(sum(i.unit_price * (i.quantity - i.cancelled_quantity)), 0)::integer AS subtotal,
       visit_paid(v.brand_id, v.id)::boolean AS paid,
       EXISTS (
           SELECT 1 FROM bills b WHERE b.brand_id = v.brand_id AND b.voided_at IS NULL AND b.visit_id = v.id
       ) AS charged
FROM visits v
LEFT JOIN reservations r ON r.brand_id = v.brand_id AND r.id = v.reservation_id
LEFT JOIN orders o ON o.brand_id = v.brand_id AND o.visit_id = v.id
LEFT JOIN order_items i ON i.brand_id = o.brand_id AND i.order_id = o.id
WHERE v.location_id = @location_id AND v.left_at IS NULL
GROUP BY v.id, r.guest_name
ORDER BY v.seated_at, v.id;

-- name: CreateVisit :one
-- id：離線收銀補傳時由裝置產生，其他是 NULL。
INSERT INTO visits (id, brand_id, location_id, reservation_id, party_size, seated_at, service_charge_percent)
VALUES (COALESCE(sqlc.narg(id)::uuid, uuidv7()), @brand_id, @location_id, @reservation_id, @party_size, @seated_at, @service_charge_percent)
RETURNING id;

-- name: HoldTableForVisit :exec
INSERT INTO table_holds (brand_id, location_id, table_id, visit_id, period)
VALUES (@brand_id, @location_id, @table_id, @visit_id::uuid, tstzrange(@starts_at::timestamptz, @ends_at::timestamptz));

-- name: ListVisitTables :many
SELECT table_id FROM table_holds WHERE visit_id = @visit_id::uuid;

-- name: ReleaseMovedTables :exec
-- 換桌時放開不再使用的桌子。直接刪除：來客、訂單與帳單都用這裡的紀錄顯示桌號，留著會顯示成兩張。
DELETE FROM table_holds WHERE visit_id = @visit_id::uuid AND table_id <> ALL(@kept::uuid[]);

-- name: GetVisit :one
SELECT v.id, v.party_size, v.seated_at, v.left_at, v.service_charge_percent, v.discount_name, v.discount_percent, v.discount_amount, COALESCE(r.guest_name, '')::text AS guest_name,
       visit_paid(v.brand_id, v.id)::boolean AS paid,
       EXISTS (
           SELECT 1 FROM bills b WHERE b.brand_id = v.brand_id AND b.voided_at IS NULL AND b.visit_id = v.id
       ) AS charged,
       EXISTS (
           SELECT 1 FROM bills b WHERE b.brand_id = v.brand_id AND b.voided_at IS NOT NULL AND b.visit_id = v.id
       ) AS voided,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = v.brand_id AND h.visit_id = v.id
           ORDER BY t.name
       )::text[] AS table_names
FROM visits v
LEFT JOIN reservations r ON r.brand_id = v.brand_id AND r.id = v.reservation_id
WHERE v.id = @id AND v.location_id = @location_id;

-- name: LockVisit :one
-- 點餐、結帳與離席都要先鎖住來客，才不會離席的同時又成立一張訂單。
-- 需要同時鎖門市時，一律先鎖門市再鎖來客，順序不同會互相等待（deadlock）。
-- voided：有作廢過的帳單，離席之後仍然可以重新結帳。
SELECT v.id, v.seated_at, v.left_at, v.service_charge_percent, v.discount_name, v.discount_percent, v.discount_amount, EXISTS (
    SELECT 1 FROM bills b WHERE b.brand_id = v.brand_id AND b.voided_at IS NOT NULL AND b.visit_id = v.id
) AS voided
FROM visits v WHERE v.id = @id AND v.location_id = @location_id FOR UPDATE;

-- name: EndVisit :exec
UPDATE visits SET left_at = @left_at::timestamptz WHERE id = @id;

-- name: ReleaseVisitTables :exec
-- 提早離開時把佔用時間縮短到現在，桌位才能給別人用；紀錄留著，之後看得出坐過哪一桌。
UPDATE table_holds
SET period = tstzrange(lower(period), LEAST(upper(period), GREATEST(@left_at::timestamptz, lower(period) + interval '1 microsecond')))
WHERE visit_id = @visit_id::uuid;

-- name: CreateVisitToken :exec
INSERT INTO visit_tokens (token_hash, brand_id, visit_id) VALUES (@token_hash, @brand_id, @visit_id);

-- name: GetVisitByToken :one
SELECT v.id, v.location_id, v.left_at, l.staff_calls_enabled, l.slug AS location_slug, l.name AS location_name,
       b.slug AS brand_slug, b.name AS brand_name, (b.suspended_at IS NOT NULL)::boolean AS suspended
FROM visit_tokens k
JOIN visits v ON v.brand_id = k.brand_id AND v.id = k.visit_id
JOIN locations l ON l.brand_id = v.brand_id AND l.id = v.location_id
JOIN brands b ON b.id = v.brand_id
WHERE k.token_hash = @token_hash;

-- name: CallStaff :exec
-- 已經在等同一種時什麼都不做，才會從第一次按的時間開始算等了多久。
INSERT INTO staff_calls (brand_id, visit_id, kind) VALUES (@brand_id, @visit_id, @kind)
ON CONFLICT (brand_id, visit_id, kind) WHERE answered_at IS NULL DO NOTHING;

-- name: ListWaitingCalls :many
-- 門市裡還在用餐的客人，還沒處理的呼叫。
SELECT c.visit_id, c.kind, c.called_at FROM staff_calls c
JOIN visits v ON v.brand_id = c.brand_id AND v.id = c.visit_id
WHERE v.location_id = @location_id AND v.left_at IS NULL AND c.answered_at IS NULL
ORDER BY c.called_at, c.id;

-- name: ListVisitCalls :many
SELECT kind, called_at FROM staff_calls
WHERE visit_id = @visit_id AND answered_at IS NULL
ORDER BY called_at, id;

-- name: AnswerCall :exec
UPDATE staff_calls SET answered_at = now() WHERE visit_id = @visit_id AND kind = @kind AND answered_at IS NULL;

-- name: AnswerAllCalls :exec
-- 結帳或離席之後，客人要的事都已經有人處理了。
UPDATE staff_calls SET answered_at = now() WHERE visit_id = @visit_id AND answered_at IS NULL;

-- name: SetStaffCalls :exec
UPDATE locations SET staff_calls_enabled = @enabled, updated_at = now() WHERE id = @id;
