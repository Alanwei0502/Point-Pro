-- 餐點備註與取消原因可能寫到顧客的個資，滿 12 個月和姓名、電話一起清除。

-- +goose Up

-- 清除成立很久的訂單的餐點備註，做法和 anonymize_orders 相同。
-- 出單機一直沒有開的話，沒印出來的單子也留著備註與稱呼；超過一天就不會再印，一起清掉。
-- +goose StatementBegin
CREATE FUNCTION anonymize_order_notes(created_before timestamptz) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    affected bigint;
BEGIN
    IF created_before > now() - interval '30 days' THEN
        RAISE EXCEPTION 'created_before is too recent';
    END IF;
    UPDATE print_jobs SET state = 'failed', content = NULL, finished_at = now()
    WHERE created_at < created_before AND finished_at IS NULL;
    UPDATE order_items i SET note = ''
    FROM orders o
    WHERE o.brand_id = i.brand_id AND o.id = i.order_id AND o.created_at < created_before AND i.note <> '';
    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION anonymize_order_notes(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION anonymize_order_notes(timestamptz) TO takotable_app;

-- 每天的排程用；沒有備註與已經清除的不在索引裡。
CREATE INDEX order_items_with_note ON order_items (order_id) WHERE note <> '';
CREATE INDEX print_jobs_unfinished ON print_jobs (created_at) WHERE finished_at IS NULL;

-- 顧客送出的內容（request）與報價（quote）也有餐點備註。操作紀錄另外存了一份取消原因，
-- API 的角色改不了操作紀錄，所以由這個函式清除，而且只清這一個欄位。
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION anonymize_online_takeouts(created_before timestamptz) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    affected bigint;
BEGIN
    IF created_before > now() - interval '30 days' THEN
        RAISE EXCEPTION 'created_before is too recent';
    END IF;
    UPDATE audit_logs SET detail = jsonb_set(detail, '{reason}', '""')
    WHERE created_at < created_before AND action = 'takeout_cancelled' AND detail ->> 'reason' <> '';
    UPDATE online_takeouts SET name = '', phone = '', cancel_reason = '', request = '[]', quote = '[]'
    WHERE created_at < created_before AND (phone <> '' OR cancel_reason <> '' OR request <> '[]');
    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$;
-- +goose StatementEnd

DROP INDEX online_takeouts_to_anonymize;
CREATE INDEX online_takeouts_to_anonymize ON online_takeouts (created_at)
    WHERE phone <> '' OR cancel_reason <> '' OR request <> '[]';
CREATE INDEX audit_logs_to_anonymize ON audit_logs (created_at)
    WHERE action = 'takeout_cancelled' AND detail ->> 'reason' <> '';

-- +goose Down

DROP INDEX audit_logs_to_anonymize;
DROP INDEX online_takeouts_to_anonymize;
CREATE INDEX online_takeouts_to_anonymize ON online_takeouts (created_at) WHERE phone <> '';
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION anonymize_online_takeouts(created_before timestamptz) RETURNS bigint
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
DROP INDEX print_jobs_unfinished;
DROP INDEX order_items_with_note;
DROP FUNCTION anonymize_order_notes(timestamptz);
