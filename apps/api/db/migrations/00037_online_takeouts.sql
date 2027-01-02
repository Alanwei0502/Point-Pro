-- 顧客在網站上點的外帶。付清之後才會建立 orders 的訂單，所以還沒付款的不會出現在
-- 廚房、待出餐、帳單與營業額，不用在每一個查詢裡排除。

-- +goose Up

CREATE TABLE online_takeouts (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    location_id uuid        NOT NULL,
    -- 顧客訂單頁的憑證，由送出時的識別碼推導；重送時用它認出是同一張。
    token_hash  bytea       NOT NULL UNIQUE,
    name        text        NOT NULL,
    phone       text        NOT NULL,
    pickup_at   timestamptz NOT NULL,
    -- 在這之前替顧客保留取餐時間。過了還沒付款就釋放，不用另外清理。
    hold_until  timestamptz NOT NULL,
    -- 顧客點的內容，扣款之前用它依最新的菜單再檢查一次。
    request     jsonb       NOT NULL,
    -- 檢查過、算好價格的內容。扣款之後照這一份成立，那時候菜單又改了也不受影響。
    quote       jsonb       NOT NULL,
    total       integer     NOT NULL,
    -- 付清之後成立的訂單。
    order_id    uuid        UNIQUE,
    created_at  timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, order_id) REFERENCES orders (brand_id, id),
    CONSTRAINT online_takeouts_total CHECK (total > 0)
);

-- 計算每個取餐時間有幾張。
CREATE INDEX online_takeouts_by_pickup ON online_takeouts (brand_id, location_id, pickup_at);
-- 每天清除個資用，已經清除的不在索引裡。
CREATE INDEX online_takeouts_to_anonymize ON online_takeouts (created_at) WHERE phone <> '';

ALTER TABLE online_takeouts ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON online_takeouts TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (quote, order_id) ON online_takeouts TO takotable_app;

-- 付款的對象多了還沒成立訂單的線上外帶。
ALTER TABLE line_payments
    ADD COLUMN takeout_id uuid,
    ADD FOREIGN KEY (brand_id, takeout_id) REFERENCES online_takeouts (brand_id, id),
    DROP CONSTRAINT line_payments_one_subject,
    ADD CONSTRAINT line_payments_one_subject CHECK (num_nonnulls(visit_id, order_id, takeout_id) = 1);
CREATE UNIQUE INDEX line_payments_confirming_takeout ON line_payments (brand_id, takeout_id) WHERE status = 'confirming';

-- 清除很久以前的稱呼與電話，做法和 anonymize_orders 相同。
-- +goose StatementBegin
CREATE FUNCTION anonymize_online_takeouts(created_before timestamptz) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    affected bigint;
BEGIN
    IF created_before > now() - interval '30 days' THEN
        RAISE EXCEPTION 'created_before is too recent';
    END IF;
    UPDATE online_takeouts SET name = '', phone = ''
    WHERE created_at < created_before AND phone <> '';
    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION anonymize_online_takeouts(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION anonymize_online_takeouts(timestamptz) TO takotable_app;

-- +goose Down

DROP FUNCTION anonymize_online_takeouts(timestamptz);
DELETE FROM line_payments WHERE takeout_id IS NOT NULL;
ALTER TABLE line_payments DROP CONSTRAINT line_payments_one_subject;
ALTER TABLE line_payments DROP COLUMN takeout_id;
ALTER TABLE line_payments ADD CONSTRAINT line_payments_one_subject CHECK (num_nonnulls(visit_id, order_id) = 1);
DROP TABLE online_takeouts;
