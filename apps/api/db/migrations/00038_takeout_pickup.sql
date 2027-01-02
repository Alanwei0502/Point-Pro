-- 廚房什麼時候開始做線上外帶，以及顧客取餐了沒有。

-- +goose Up

ALTER TABLE online_takeouts
    -- 廚房從這時候開始做。送出時就決定：店長之後改了準備時間，已經收的單不會跟著提早或延後。
    ADD COLUMN start_at   timestamptz,
    -- 廚房單什麼時候加入列印工作。還沒印的由背景工作在 start_at 印。
    ADD COLUMN printed_at timestamptz;
UPDATE online_takeouts t SET
    start_at = t.pickup_at - make_interval(mins => l.takeout_lead_minutes),
    -- 之前的做法是成立時就印。
    printed_at = CASE WHEN t.order_id IS NOT NULL THEN now() END
FROM locations l WHERE l.brand_id = t.brand_id AND l.id = t.location_id;
ALTER TABLE online_takeouts ALTER COLUMN start_at SET NOT NULL;
CREATE INDEX online_takeouts_to_print ON online_takeouts (start_at) WHERE order_id IS NOT NULL AND printed_at IS NULL;
GRANT UPDATE (printed_at) ON online_takeouts TO takotable_app;

-- 做完了也要留在待出餐，到顧客取餐為止。和 unpaid_takeout 一樣放在 orders 上，才用得到部分索引。
ALTER TABLE orders ADD COLUMN awaiting_pickup boolean NOT NULL DEFAULT false;
UPDATE orders o SET awaiting_pickup = true
FROM online_takeouts t WHERE t.brand_id = o.brand_id AND t.order_id = o.id;
CREATE INDEX orders_awaiting_pickup ON orders (brand_id, location_id) WHERE awaiting_pickup;
GRANT UPDATE (awaiting_pickup) ON orders TO takotable_app;

-- 該開始做而還沒印廚房單的。背景工作不屬於任何品牌，做法和 unsettled_line_payments 相同。
-- 超過一天的不再印：出單機也不會印一天前的單子。
-- +goose StatementBegin
CREATE FUNCTION takeouts_to_print(at timestamptz) RETURNS TABLE (brand_id uuid, id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
    SELECT t.brand_id, t.id
    FROM online_takeouts t
    WHERE t.order_id IS NOT NULL AND t.printed_at IS NULL AND t.start_at <= at AND t.start_at > at - interval '1 day'
    ORDER BY t.start_at
    LIMIT 100;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION takeouts_to_print(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION takeouts_to_print(timestamptz) TO takotable_app;

-- +goose Down

DROP FUNCTION takeouts_to_print(timestamptz);
REVOKE UPDATE (awaiting_pickup) ON orders FROM takotable_app;
ALTER TABLE orders DROP COLUMN awaiting_pickup;
REVOKE UPDATE (printed_at) ON online_takeouts FROM takotable_app;
ALTER TABLE online_takeouts DROP COLUMN start_at, DROP COLUMN printed_at;
