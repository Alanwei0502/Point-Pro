-- name: ListStations :many
SELECT id, name FROM stations ORDER BY id;

-- name: CreateStation :one
INSERT INTO stations (brand_id, name) VALUES (@brand_id, @name) RETURNING id;

-- name: RenameStation :execrows
UPDATE stations SET name = @name WHERE id = @id;

-- name: DeleteStation :execrows
DELETE FROM stations WHERE id = @id;

-- name: ListStationPrinters :many
-- 已經移除的出單機不算，那一區就不印。
SELECT s.station_id, s.printer_id FROM station_printers s
JOIN printers p ON p.brand_id = s.brand_id AND p.id = s.printer_id
WHERE s.location_id = @location_id AND p.revoked_at IS NULL;

-- name: ClearStationPrinters :exec
DELETE FROM station_printers WHERE location_id = @location_id;

-- name: SetStationPrinter :exec
INSERT INTO station_printers (brand_id, location_id, station_id, printer_id)
VALUES (@brand_id, @location_id, sqlc.narg(station_id), @printer_id);

-- name: GetKitchenOrder :one
-- 廚房單最上面的內容。
SELECT o.number, o.customer_name, to_char(o.created_at AT TIME ZONE l.timezone, 'HH24:MI')::text AS local_time,
       COALESCE(to_char(n.pickup_at AT TIME ZONE l.timezone, 'HH24:MI'), '')::text AS pickup_time,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = o.brand_id AND h.visit_id = o.visit_id
           ORDER BY t.name
       )::text[] AS table_names
FROM orders o
JOIN locations l ON l.brand_id = o.brand_id AND l.id = o.location_id
LEFT JOIN online_takeouts n ON n.brand_id = o.brand_id AND n.order_id = o.id
WHERE o.id = @id AND o.location_id = @location_id;
