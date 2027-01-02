-- 店家取消線上外帶並全額退款。

-- +goose Up

ALTER TABLE online_takeouts
    -- 取消之後帳單作廢、款項退回 LINE Pay，這張訂單就結束了，不能再改收現金。
    ADD COLUMN cancelled_at  timestamptz,
    -- 寫給顧客看的原因，可以不寫。
    ADD COLUMN cancel_reason text NOT NULL DEFAULT '';
GRANT UPDATE (cancelled_at, cancel_reason) ON online_takeouts TO takotable_app;

-- 取消的不用印。
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION takeouts_to_print(at timestamptz) RETURNS TABLE (brand_id uuid, id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
    SELECT t.brand_id, t.id
    FROM online_takeouts t
    WHERE t.order_id IS NOT NULL AND t.printed_at IS NULL AND t.cancelled_at IS NULL
      AND t.start_at <= at AND t.start_at > at - interval '1 day'
    ORDER BY t.start_at
    LIMIT 100;
$$;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION takeouts_to_print(at timestamptz) RETURNS TABLE (brand_id uuid, id uuid)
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
REVOKE UPDATE (cancelled_at, cancel_reason) ON online_takeouts FROM takotable_app;
ALTER TABLE online_takeouts DROP COLUMN cancelled_at, DROP COLUMN cancel_reason;
