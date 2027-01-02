-- 平台管理者停用品牌：後台變成唯讀，顧客頁暫停。

-- +goose Up

ALTER TABLE brands ADD COLUMN suspended_at timestamptz;

-- API 平常的角色不能改停用狀態，只能透過下面的 set_brand_suspended。
REVOKE UPDATE ON brands FROM takotable_app;
GRANT UPDATE (name, updated_at) ON brands TO takotable_app;

-- 設定這個交易目前的品牌。品牌停用時把交易改成唯讀，所有寫入都由資料庫擋下，
-- 不必在每支 API 檢查。交易一旦變成唯讀就不能改回來。
-- +goose StatementBegin
CREATE FUNCTION enter_brand(brand_id uuid) RETURNS void
    LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM set_config('app.brand_id', enter_brand.brand_id::text, true);
    IF EXISTS (SELECT FROM brands b WHERE b.id = enter_brand.brand_id AND b.suspended_at IS NOT NULL) THEN
        PERFORM set_config('transaction_read_only', 'on', true);
    END IF;
END;
$$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW my_memberships AS
SELECT b.id   AS brand_id,
       b.slug AS brand_slug,
       b.name AS brand_name,
       m.id   AS member_id,
       m.role,
       m.display_name,
       (b.suspended_at IS NOT NULL)::boolean AS suspended
FROM members m
JOIN brands b ON b.id = m.brand_id
WHERE m.cognito_sub = current_setting('app.user_sub', true);

CREATE OR REPLACE VIEW public_brands AS
SELECT id, slug, name, (suspended_at IS NOT NULL)::boolean AS suspended FROM brands;

-- ---- 平台管理者 ----
-- 只能看到品牌列表與停用品牌，看不到品牌的業務資料。
-- 是不是平台管理者由 API 依 Cognito 群組判斷；這裡的設定是第二道防線，避免其他程式誤用。

CREATE VIEW platform_brands AS
SELECT b.id, b.slug, b.name, b.created_at, b.suspended_at,
       (SELECT count(*) FROM locations l WHERE l.brand_id = b.id) AS location_count
FROM brands b
WHERE current_setting('app.platform_admin', true) = 'on';

GRANT SELECT ON platform_brands TO takotable_app;

-- 平台管理者不是品牌的成員，所以沒有成員 ID。
ALTER TABLE audit_logs ALTER COLUMN actor_member_id DROP NOT NULL;

-- 停用或重新啟用品牌，並寫進該品牌的稽核紀錄。找不到品牌時回傳 false。
-- +goose StatementBegin
CREATE FUNCTION set_brand_suspended(brand_slug text, suspend boolean) RETURNS boolean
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

DROP FUNCTION set_brand_suspended(text, boolean);
UPDATE audit_logs SET actor_member_id = '00000000-0000-0000-0000-000000000000' WHERE actor_member_id IS NULL;
ALTER TABLE audit_logs ALTER COLUMN actor_member_id SET NOT NULL;
DROP VIEW platform_brands;

DROP VIEW public_brands;
CREATE VIEW public_brands AS SELECT id, slug, name FROM brands;
GRANT SELECT ON public_brands TO takotable_app;

DROP VIEW my_memberships;
CREATE VIEW my_memberships AS
SELECT b.id   AS brand_id,
       b.slug AS brand_slug,
       b.name AS brand_name,
       m.id   AS member_id,
       m.role,
       m.display_name
FROM members m
JOIN brands b ON b.id = m.brand_id
WHERE m.cognito_sub = current_setting('app.user_sub', true);
GRANT SELECT ON my_memberships TO takotable_app;

DROP FUNCTION enter_brand(uuid);
REVOKE UPDATE (name, updated_at) ON brands FROM takotable_app;
GRANT UPDATE ON brands TO takotable_app;
ALTER TABLE brands DROP COLUMN suspended_at;
