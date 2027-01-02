-- name: NextOrderNumber :one
-- 要先用 LockLocation 鎖住門市。
UPDATE locations SET last_order_number = last_order_number % 999 + 1 WHERE id = @id
RETURNING last_order_number;

-- name: FindOrderByRequest :one
SELECT id, visit_id FROM orders WHERE request_id = @request_id;

-- name: CreateOrder :one
-- id 與 created_at：離線收銀補傳時才有。那時客人已經在現場等餐，不用叫號。
-- 有沒有「取餐」這一步，成立時就決定：店長之後改設定，不會影響已經成立的訂單。
INSERT INTO orders (id, created_at, brand_id, location_id, number, visit_id, customer_name, placed_by, request_id, unpaid_takeout, awaiting_pickup)
VALUES (COALESCE(sqlc.narg(id)::uuid, uuidv7()), COALESCE(sqlc.narg(created_at)::timestamptz, now()), @brand_id, @location_id, @number, @visit_id, sqlc.narg(customer_name)::text, @placed_by, @request_id,
        sqlc.narg(customer_name)::text IS NOT NULL,
        sqlc.narg(customer_name)::text IS NOT NULL AND sqlc.narg(id)::uuid IS NULL AND (SELECT l.pickup_board_enabled FROM locations l WHERE l.id = @location_id))
RETURNING id;

-- name: CreateOrderItem :one
INSERT INTO order_items (id, brand_id, order_id, menu_item_id, name, options, unit_price, note, quantity, served_quantity, is_set, set_item_id, station_id)
VALUES (COALESCE(sqlc.narg(id)::uuid, uuidv7()), @brand_id, @order_id, @menu_item_id, @name, @options, @unit_price, @note, @quantity, @served_quantity, @is_set, sqlc.narg(set_item_id), (
    SELECT c.station_id FROM menu_items i
    JOIN menu_categories c ON c.brand_id = i.brand_id AND c.id = i.category_id
    WHERE i.id = @menu_item_id
))
RETURNING id;

-- name: CountGuestOrdersSince :one
-- 顧客自己送的，不含店員代點。
SELECT count(*) FROM orders WHERE visit_id = @visit_id::uuid AND placed_by IS NULL AND created_at > @since;

-- name: ListVisitOrders :many
SELECT o.id, o.number, o.visit_id, o.customer_name, o.placed_by, o.created_at,
       visit_paid(o.brand_id, o.visit_id)::boolean AS paid
FROM orders o WHERE o.visit_id = @visit_id::uuid ORDER BY o.id;

-- name: GetTakeoutOrder :one
SELECT id, number, discount_name, discount_percent, discount_amount FROM orders WHERE id = @id AND location_id = @location_id AND visit_id IS NULL;

-- name: ListPendingOrders :many
-- 還有品項沒上完、外帶還沒結帳，或外帶還沒有人來拿的訂單。
-- 先點的在前面；線上外帶依取餐時間排列，晚一點才要拿的在後面。
-- 離席的不列：客人已經走了，同一張桌子可能坐了下一組，照單子送會送錯。
-- 只看最近一天，歷史訂單再多也不會變慢；沒收到錢、沒人拿的外帶例外，不管過了幾天都要找得到。
SELECT o.id, o.number, o.visit_id, o.customer_name, o.placed_by, o.created_at, o.discount_name, o.discount_percent, o.discount_amount,
       (visit_paid(o.brand_id, o.visit_id) OR EXISTS (
           SELECT 1 FROM bills b WHERE b.brand_id = o.brand_id AND b.voided_at IS NULL AND b.order_id = o.id
       ))::boolean AS paid,
       o.awaiting_pickup, n.pickup_at, n.start_at, n.phone,
       ARRAY(
           SELECT t.name FROM table_holds h
           JOIN dining_tables t ON t.brand_id = h.brand_id AND t.id = h.table_id
           WHERE h.brand_id = o.brand_id AND h.visit_id = o.visit_id
           ORDER BY t.name
       )::text[] AS table_names
FROM orders o
LEFT JOIN online_takeouts n ON n.brand_id = o.brand_id AND n.order_id = o.id
WHERE o.location_id = @location_id AND (o.created_at > now() - interval '24 hours' OR o.unpaid_takeout OR o.awaiting_pickup) AND n.cancelled_at IS NULL AND NOT EXISTS (
    SELECT 1 FROM visits v WHERE v.brand_id = o.brand_id AND v.id = o.visit_id AND v.left_at IS NOT NULL
) AND (o.awaiting_pickup OR EXISTS (
    SELECT 1 FROM order_items i
    WHERE i.brand_id = o.brand_id AND i.order_id = o.id AND (
        i.served_quantity + i.cancelled_quantity < i.quantity
        OR (o.unpaid_takeout AND i.cancelled_quantity < i.quantity AND i.unit_price > 0)
    )
))
ORDER BY COALESCE(n.pickup_at, o.created_at), o.id;

-- name: ListOrderItems :many
SELECT * FROM order_items WHERE order_id = ANY(@order_ids::uuid[]) ORDER BY id;

-- name: GetOrderItem :one
-- started_quantity：已經開始上的份數，不能取消。套餐只要上了其中一道就算。
SELECT EXISTS (SELECT 1 FROM online_takeouts t WHERE t.brand_id = o.brand_id AND t.order_id = o.id) AS online,
       i.id, i.name, i.version, i.quantity, i.cancelled_quantity, i.is_set, i.set_item_id, o.id AS order_id, o.number, o.visit_id,
       GREATEST(i.served_quantity, (SELECT max(p.served_quantity) FROM order_items p WHERE p.set_item_id = i.id))::integer AS started_quantity
FROM order_items i
JOIN orders o ON o.brand_id = i.brand_id AND o.id = i.order_id
WHERE i.id = @id AND o.location_id = @location_id;

-- name: SetItemServed :execrows
UPDATE order_items SET served_quantity = @served_quantity, version = version + 1
WHERE id = @id AND version = @version;

-- name: LockOrderItem :exec
SELECT 1 FROM order_items WHERE id = @id FOR UPDATE;

-- name: SyncSetServed :exec
-- 套餐上完幾份，由最慢的那一道決定。版本一起加 1：正要取消這份套餐的人會知道已經開始上菜。
UPDATE order_items s SET version = version + 1, served_quantity = (
    SELECT min(p.served_quantity) FROM order_items p WHERE p.set_item_id = s.id
)
WHERE s.id = @id;

-- name: CancelSetParts :exec
UPDATE order_items SET cancelled_quantity = cancelled_quantity + @quantity, version = version + 1
WHERE set_item_id = @set_item_id::uuid;

-- name: CancelItem :execrows
UPDATE order_items SET cancelled_quantity = cancelled_quantity + @quantity, version = version + 1
WHERE id = @id AND version = @version;

-- name: EndPickupIfCancelled :exec
-- 整張都取消了，沒有東西可以拿。
UPDATE orders o SET awaiting_pickup = false
WHERE o.id = @id AND o.awaiting_pickup AND NOT EXISTS (
    SELECT 1 FROM order_items i WHERE i.brand_id = o.brand_id AND i.order_id = o.id AND i.cancelled_quantity < i.quantity
);

-- name: SetPickupBoard :exec
UPDATE locations SET pickup_board_enabled = @enabled, updated_at = now() WHERE id = @id;

-- name: PauseOrdering :exec
UPDATE locations SET ordering_paused_until = now() + make_interval(mins => @minutes::integer) WHERE id = @id;

-- name: ResumeOrdering :exec
UPDATE locations SET ordering_paused_until = NULL WHERE id = @id;

-- name: GetOrderingPause :one
-- 沒有暫停或時間已經過了就查不到。local_time 是門市當地的時間，顧客的手機可能在別的時區。
SELECT ordering_paused_until::timestamptz AS until, to_char(ordering_paused_until AT TIME ZONE timezone, 'HH24:MI')::text AS local_time
FROM locations WHERE id = @id AND ordering_paused_until > now();
