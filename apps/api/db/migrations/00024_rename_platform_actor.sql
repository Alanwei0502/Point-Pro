-- 產品改名為章魚小二：平台停用或恢復品牌時，稽核紀錄的操作人用新名稱。
-- 函式的其他部分和 00010 相同。已經寫入的紀錄不改，保留當時的名稱。

-- +goose Up

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_brand_suspended(brand_slug text, suspend boolean) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    target uuid;
BEGIN
    IF current_setting('app.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin only' USING ERRCODE = 'insufficient_privilege';
    END IF;
    SELECT id INTO target FROM brands WHERE slug = brand_slug FOR UPDATE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    -- 狀態沒有改變時不做事，重複按也只會有一筆紀錄。
    UPDATE brands SET suspended_at = CASE WHEN suspend THEN now() END, updated_at = now()
    WHERE id = target AND (suspended_at IS NOT NULL) <> suspend;
    IF FOUND THEN
        INSERT INTO audit_logs (brand_id, actor_name, action)
        VALUES (target, '章魚小二', CASE WHEN suspend THEN 'brand_suspended' ELSE 'brand_resumed' END);
    END IF;
    RETURN true;
END;
$$;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_brand_suspended(brand_slug text, suspend boolean) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    target uuid;
BEGIN
    IF current_setting('app.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin only' USING ERRCODE = 'insufficient_privilege';
    END IF;
    SELECT id INTO target FROM brands WHERE slug = brand_slug FOR UPDATE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    -- 狀態沒有改變時不做事，重複按也只會有一筆紀錄。
    UPDATE brands SET suspended_at = CASE WHEN suspend THEN now() END, updated_at = now()
    WHERE id = target AND (suspended_at IS NOT NULL) <> suspend;
    IF FOUND THEN
        INSERT INTO audit_logs (brand_id, actor_name, action)
        VALUES (target, 'Point Pro', CASE WHEN suspend THEN 'brand_suspended' ELSE 'brand_resumed' END);
    END IF;
    RETURN true;
END;
$$;
-- +goose StatementEnd
