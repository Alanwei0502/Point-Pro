-- 查詢桌位佔用不再掃過所有歷史資料，並清除外帶訂單裡的個資。

-- +goose Up

-- 查詢條件原本只有 period && 範圍。RLS 會先確認每一列是目前的品牌，才執行沒有標記為
-- LEAKPROOF 的運算，&& 就是其中之一，所以索引用不到，資料越多越慢。
-- 時間的比較是 LEAKPROOF，把結束時間獨立成一欄就能用索引跳過已經結束的。
ALTER TABLE table_holds
    ADD COLUMN ends_at timestamptz NOT NULL GENERATED ALWAYS AS (upper(period)) STORED;

CREATE INDEX table_holds_by_end ON table_holds (brand_id, location_id, ends_at);
DROP INDEX table_holds_by_location; -- 上面的索引前兩欄相同，可以取代它

-- 清除成立很久的外帶訂單的取餐稱呼，做法和 anonymize_reservations 相同。
-- 清成空字串而不是 NULL：有沒有稱呼用來分辨外帶與內用。
-- +goose StatementBegin
CREATE FUNCTION anonymize_orders(created_before timestamptz) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    affected bigint;
BEGIN
    IF created_before > now() - interval '30 days' THEN
        RAISE EXCEPTION 'created_before is too recent';
    END IF;
    UPDATE orders SET customer_name = ''
    WHERE created_at < created_before AND customer_name <> '';
    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION anonymize_orders(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION anonymize_orders(timestamptz) TO takotable_app;

-- 每天的排程用；內用與已經清除的不在索引裡。
CREATE INDEX orders_to_anonymize ON orders (created_at) WHERE customer_name <> '';

-- +goose Down

DROP INDEX orders_to_anonymize;
DROP FUNCTION anonymize_orders(timestamptz);
CREATE INDEX table_holds_by_location ON table_holds (brand_id, location_id);
DROP INDEX table_holds_by_end;
ALTER TABLE table_holds DROP COLUMN ends_at;
