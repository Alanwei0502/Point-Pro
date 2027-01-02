-- 依顧客的要求刪除個資時，操作紀錄裡的取消原因也要清空，不留到滿 12 個月。

-- +goose Up

-- API 的角色改不了操作紀錄，所以由這個函式清除，而且只清這一個欄位。
-- 不收參數：只找目前的品牌裡，線上外帶的電話已經清空的，傳錯也清不到別人的。
-- +goose StatementBegin
CREATE FUNCTION erase_cancel_reasons() RETURNS void
    LANGUAGE sql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
    UPDATE audit_logs a SET detail = jsonb_set(a.detail, '{reason}', '""')
    FROM online_takeouts t
    WHERE a.brand_id = current_brand_id() AND a.action = 'takeout_cancelled' AND a.detail ->> 'reason' <> ''
      AND t.brand_id = a.brand_id AND t.order_id = (a.detail ->> 'order_id')::uuid AND t.phone = '';
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION erase_cancel_reasons() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION erase_cancel_reasons() TO takotable_app;

-- +goose Down

DROP FUNCTION erase_cancel_reasons();
