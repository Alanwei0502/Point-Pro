-- name: ListOpeningHours :many
SELECT weekday, to_char(opens_at, 'HH24:MI') AS opens_at, to_char(closes_at, 'HH24:MI') AS closes_at
FROM opening_hours WHERE location_id = @location_id
ORDER BY weekday, opens_at;

-- name: UpdateBookingRules :exec
UPDATE locations
SET slot_minutes = @slot_minutes, dining_minutes = @dining_minutes, booking_days = @booking_days, updated_at = now()
WHERE id = @id;

-- name: ClearOpeningHours :exec
DELETE FROM opening_hours WHERE location_id = @location_id;

-- name: CreateOpeningHours :exec
INSERT INTO opening_hours (brand_id, location_id, weekday, opens_at, closes_at)
VALUES (@brand_id, @location_id, @weekday, CAST(@opens_at::text AS time), CAST(@closes_at::text AS time));

-- name: ListTables :many
SELECT id, name, capacity, online_bookable, shape, plan_x, plan_y, plan_width, plan_height FROM dining_tables
WHERE location_id = @location_id AND archived_at IS NULL
ORDER BY name, id;

-- name: TableHasUpcomingHolds :one
SELECT EXISTS (
    SELECT 1 FROM table_holds h
    LEFT JOIN visits v ON v.brand_id = h.brand_id AND v.id = h.visit_id
    WHERE h.table_id = @table_id AND (upper(h.period) > now() OR (v.id IS NOT NULL AND v.left_at IS NULL))
);

-- name: LockLocation :exec
-- 讓同一家門市的桌位分配排隊執行：後面的人等前面的 commit，看到的才是最新的空桌。
SELECT id FROM locations WHERE id = @id FOR UPDATE;

-- name: ListHolds :many
-- 和指定時間範圍重疊的桌位佔用。ends_at 的條件看似多餘，但只有它能用索引（migration 00014）。
SELECT h.table_id, lower(h.period)::timestamptz AS starts_at, h.ends_at, h.reservation_id, h.visit_id,
       v.reservation_id AS visit_reservation_id, COALESCE(v.party_size, r.party_size)::integer AS party_size
FROM table_holds h
LEFT JOIN visits v ON v.brand_id = h.brand_id AND v.id = h.visit_id
LEFT JOIN reservations r ON r.brand_id = h.brand_id AND r.id = h.reservation_id
WHERE h.location_id = @location_id
  AND h.ends_at > @from_time::timestamptz
  AND h.period && tstzrange(@from_time::timestamptz, @until_time::timestamptz)
ORDER BY starts_at, h.id;

-- name: CountUpcomingReservations :one
-- 同一個 email 在這家門市還沒到的訂位。total 包含已經取消的。
SELECT count(*) FILTER (WHERE status = 'confirmed') AS active, count(*) AS total
FROM reservations
WHERE location_id = @location_id AND starts_at > @after_time AND lower(guest_email) = lower(@email::text);

-- name: CreateReservation :one
INSERT INTO reservations (brand_id, location_id, token_hash, starts_at, ends_at, party_size,
                          guest_name, guest_phone, guest_email, note)
VALUES (@brand_id, @location_id, @token_hash, @starts_at, @ends_at, @party_size,
        @guest_name, @guest_phone, @guest_email, @note)
RETURNING id;

-- name: FindReservationByToken :one
SELECT id, location_id, status, starts_at, party_size, guest_name, guest_phone, guest_email, note
FROM reservations WHERE token_hash = @token_hash;

-- name: UpdateReservation :exec
-- token_hash 是 NULL 時沿用原本的連結。
UPDATE reservations
SET starts_at = @starts_at, ends_at = @ends_at, party_size = @party_size, guest_name = @guest_name,
    guest_phone = @guest_phone, guest_email = @guest_email, note = @note,
    token_hash = COALESCE(sqlc.narg('token_hash')::bytea, token_hash), updated_at = now()
WHERE id = @id;

-- name: HoldTables :exec
INSERT INTO table_holds (brand_id, location_id, table_id, reservation_id, period)
SELECT @brand_id, @location_id, t.id, @reservation_id::uuid, tstzrange(@starts_at::timestamptz, @ends_at::timestamptz)
FROM unnest(@table_ids::uuid[]) AS t(id);

-- name: ListReservationTables :many
SELECT table_id FROM table_holds WHERE reservation_id = @reservation_id::uuid;

-- name: ReleaseReservationTables :exec
DELETE FROM table_holds WHERE reservation_id = @reservation_id::uuid;

-- name: ListReservations :many
-- search 是空字串時列出全部；否則只列出姓名或電話符合、還在等待的。電話只比對數字，所以要先去掉其他符號。
SELECT r.id, r.status, r.starts_at, r.ends_at, r.party_size, r.guest_name, r.guest_phone, r.guest_email, r.note,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           LEFT JOIN visits v ON v.brand_id = h.brand_id AND v.id = h.visit_id
           -- 入座之後桌位改由來客佔用。
           WHERE h.brand_id = r.brand_id AND r.id IN (h.reservation_id, v.reservation_id)
           ORDER BY t.name
       )::text[] AS table_names,
       (SELECT count(*) FROM reservations p
        WHERE p.brand_id = r.brand_id AND p.location_id = r.location_id AND p.id <> r.id
          AND p.guest_phone_key = r.guest_phone_key AND p.guest_phone_key <> '' AND p.status = 'seated') AS past_visits,
       (SELECT count(*) FROM reservations p
        WHERE p.brand_id = r.brand_id AND p.location_id = r.location_id AND p.id <> r.id
          AND p.guest_phone_key = r.guest_phone_key AND p.guest_phone_key <> '' AND p.status = 'no_show') AS past_no_shows
FROM reservations r
WHERE r.location_id = @location_id AND r.starts_at >= @from_time
  AND r.starts_at < COALESCE(sqlc.narg('until_time')::timestamptz, 'infinity')
  AND (@search::text = '' OR (r.status = 'confirmed' AND (
      strpos(lower(r.guest_name), lower(@search::text)) > 0
      OR (@digits::text <> '' AND strpos(regexp_replace(r.guest_phone, '[^0-9]', '', 'g'), @digits::text) > 0)
  )))
ORDER BY r.starts_at, r.id
LIMIT sqlc.narg('max_rows')::integer;

-- name: CountReservationsByDay :many
-- 門市當地的每一天有幾組、幾位。取消與未到的不算。
SELECT to_char(starts_at AT TIME ZONE @timezone::text, 'YYYY-MM-DD') AS date,
       count(*) AS reservations, sum(party_size)::bigint AS people
FROM reservations
WHERE location_id = @location_id AND starts_at >= @from_time AND starts_at < @until_time
  AND status IN ('confirmed', 'seated')
GROUP BY 1;

-- name: GetReservationByToken :one
SELECT r.id, r.status, r.starts_at, r.party_size, r.guest_name,
       l.name AS location_name, l.timezone, b.name AS brand_name
FROM reservations r
JOIN locations l ON l.brand_id = r.brand_id AND l.id = r.location_id
JOIN brands b ON b.id = r.brand_id
WHERE r.token_hash = @token_hash;

-- name: CloseReservation :one
-- 只有還在等待的訂位可以入座、取消或標記未到；重複操作不會影響任何資料。
UPDATE reservations SET status = @status, updated_at = now()
WHERE id = @id AND status = 'confirmed'
RETURNING location_id;

-- name: LockReservation :exec
-- 修改訂位時先鎖住它，順序和取消相同（訂位、桌位佔用）；順序不同會互相等待（deadlock）。
SELECT id FROM reservations WHERE id = @id FOR UPDATE;

-- name: GetReservation :one
SELECT id, status, starts_at, ends_at, party_size, guest_name, guest_email FROM reservations WHERE id = @id AND location_id = @location_id;

-- name: ListOverdueTables :many
-- 超過預計時間、客人還沒離席的桌位。
SELECT h.table_id, h.ends_at, v.id AS visit_id, v.reservation_id, v.party_size FROM visits v
JOIN table_holds h ON h.brand_id = v.brand_id AND h.visit_id = v.id
WHERE v.location_id = @location_id AND v.left_at IS NULL AND h.ends_at <= @now::timestamptz;

-- name: AnonymizeReservations :one
SELECT anonymize_reservations(@ended_before)::bigint AS affected;

-- name: AnonymizeOrders :one
SELECT anonymize_orders(@created_before)::bigint AS affected;

-- name: AnonymizeOrderNotes :one
SELECT anonymize_order_notes(@created_before)::bigint AS affected;

-- name: AnonymizeOnlineTakeouts :one
SELECT anonymize_online_takeouts(@created_before)::bigint AS affected;
