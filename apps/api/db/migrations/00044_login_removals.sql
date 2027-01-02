-- 成員離開所有品牌之後，刪除他的登入帳號。帳號在 Cognito，這裡只記下要刪除誰、什麼時候。

-- +goose Up

-- 登入帳號不屬於任何品牌，所以沒有 brand_id。沒有 policy，API 的角色不能直接讀寫，
-- 只能經過下面的函式。
CREATE TABLE login_removals (
    cognito_sub text PRIMARY KEY,
    due_at      timestamptz NOT NULL,
    claimed_at  timestamptz, -- 開始刪除的時間。之後就不能再加入品牌，因為不知道帳號還在不在
    deleted_at  timestamptz
);
ALTER TABLE login_removals ENABLE ROW LEVEL SECURITY;

-- 每次移除成員都先排入，到期時才檢查是不是還屬於別的品牌：
-- 兩個品牌同時移除同一個人時，各自都會看到另一個品牌還有他，當下檢查就沒有人會排入。
-- +goose StatementBegin
CREATE FUNCTION schedule_login_removal() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
BEGIN
    INSERT INTO login_removals (cognito_sub, due_at) VALUES (OLD.cognito_sub, now() + interval '7 days')
    ON CONFLICT (cognito_sub) DO UPDATE SET due_at = excluded.due_at;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER members_schedule_login_removal AFTER DELETE ON members
    FOR EACH ROW WHEN (OLD.cognito_sub IS NOT NULL) EXECUTE FUNCTION schedule_login_removal();

-- 加入品牌就取消刪除。已經開始刪除的話拒絕：access token 在帳號刪除之後還能用一小時，
-- 這時候加入，成員資料會對應到一個不能登入的帳號。
-- +goose StatementBegin
CREATE FUNCTION keep_login() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
BEGIN
    DELETE FROM login_removals WHERE cognito_sub = NEW.cognito_sub AND claimed_at IS NULL;
    IF EXISTS (SELECT FROM login_removals WHERE cognito_sub = NEW.cognito_sub) THEN
        RAISE EXCEPTION 'login has been removed' USING ERRCODE = 'TK001';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER members_keep_login BEFORE INSERT ON members
    FOR EACH ROW WHEN (NEW.cognito_sub IS NOT NULL) EXECUTE FUNCTION keep_login();

-- 取出到期、而且不屬於任何品牌的帳號，包含上次刪除失敗的。
-- +goose StatementBegin
CREATE FUNCTION claim_login_removals() RETURNS SETOF text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    sub text;
BEGIN
    -- 刪除之後多留一天，擋下還沒過期的 access token。
    DELETE FROM login_removals WHERE deleted_at < now() - interval '1 day';
    FOR sub IN
        SELECT cognito_sub FROM login_removals WHERE due_at <= now() AND deleted_at IS NULL
        FOR UPDATE SKIP LOCKED
    LOOP
        IF EXISTS (SELECT FROM members WHERE cognito_sub = sub) THEN
            DELETE FROM login_removals WHERE cognito_sub = sub;
        ELSE
            UPDATE login_removals SET claimed_at = now() WHERE cognito_sub = sub;
            RETURN NEXT sub;
        END IF;
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- 回報結果。removed 是 false 代表決定保留這個帳號（平台管理者）。
-- +goose StatementBegin
CREATE FUNCTION finish_login_removal(sub text, removed boolean) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
BEGIN
    IF removed THEN
        UPDATE login_removals SET deleted_at = now() WHERE cognito_sub = sub AND claimed_at IS NOT NULL;
    ELSE
        DELETE FROM login_removals WHERE cognito_sub = sub AND claimed_at IS NOT NULL;
    END IF;
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION schedule_login_removal(), keep_login(), claim_login_removals(), finish_login_removal(text, boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION claim_login_removals(), finish_login_removal(text, boolean) TO takotable_app;

-- +goose Down

DROP TRIGGER members_keep_login ON members;
DROP TRIGGER members_schedule_login_removal ON members;
DROP FUNCTION finish_login_removal(text, boolean);
DROP FUNCTION claim_login_removals();
DROP FUNCTION keep_login();
DROP FUNCTION schedule_login_removal();
DROP TABLE login_removals;
