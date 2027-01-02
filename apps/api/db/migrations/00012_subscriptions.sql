-- 品牌的訂閱（切片 11）。付款與續訂由 Stripe 處理，這裡只存 API 需要的結果。

-- +goose Up

CREATE TYPE plan AS ENUM ('free', 'pro');

-- 沒有資料代表從來沒有訂閱過，是免費方案。
CREATE TABLE subscriptions (
    brand_id       uuid        PRIMARY KEY REFERENCES brands (id),
    -- Stripe 的客戶編號，一個品牌固定用同一個。
    customer_id    text        NOT NULL UNIQUE,
    plan           plan        NOT NULL DEFAULT 'free',
    -- 續訂扣款失敗，Stripe 還在重試。這段期間仍然是付費方案。
    payment_failed boolean     NOT NULL DEFAULT false,
    renews_at      timestamptz,
    -- 已經取消，用到這個時間為止。
    ends_at        timestamptz,
    -- 開始向 Stripe 查詢的時間，用來丟掉比較舊的結果。
    checked_at     timestamptz NOT NULL DEFAULT '-infinity'
);

ALTER TABLE subscriptions ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON subscriptions TO takotable_app
    USING (brand_id = current_brand_id());
-- 不能直接改方案，只能透過下面的 save_subscription。
GRANT SELECT, INSERT (brand_id, customer_id) ON subscriptions TO takotable_app;

-- 存下 Stripe 目前的訂閱狀態，方案改變時寫進該品牌的稽核紀錄。找不到客戶時回傳 false。
-- Stripe 的通知只有客戶編號，不知道是哪個品牌；停用的品牌也要能更新，所以不經過 enter_brand。
-- +goose StatementBegin
CREATE FUNCTION save_subscription(
    customer text, new_plan plan, failed boolean, renews timestamptz, ends timestamptz, checked timestamptz
) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    old subscriptions;
BEGIN
    SELECT * INTO old FROM subscriptions WHERE customer_id = customer FOR UPDATE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    IF old.checked_at >= checked THEN
        RETURN true;
    END IF;
    UPDATE subscriptions
    SET plan = new_plan, payment_failed = failed, renews_at = renews, ends_at = ends, checked_at = checked
    WHERE brand_id = old.brand_id;
    IF old.plan <> new_plan THEN
        INSERT INTO audit_logs (brand_id, actor_name, action)
        VALUES (old.brand_id, 'Stripe', CASE new_plan WHEN 'pro' THEN 'plan_upgraded' ELSE 'plan_downgraded' END);
    END IF;
    RETURN true;
END;
$$;
-- +goose StatementEnd

-- +goose Down

DROP FUNCTION save_subscription(text, plan, boolean, timestamptz, timestamptz, timestamptz);
DROP TABLE subscriptions;
DROP TYPE plan;
