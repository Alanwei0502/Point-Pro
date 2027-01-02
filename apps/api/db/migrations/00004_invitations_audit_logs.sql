-- 邀請成員與稽核紀錄。

-- +goose Up

-- ---- 邀請 ----

CREATE TABLE invitations (
    id           uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id     uuid        NOT NULL REFERENCES brands (id),
    -- 只存雜湊值：資料庫外洩時，也拼不出可以使用的邀請連結。
    token_hash   bytea       NOT NULL UNIQUE,
    role         member_role NOT NULL,
    display_name text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    accepted_at  timestamptz,

    UNIQUE (brand_id, id),
    -- 店員沒有 Cognito 帳號，由店長直接建立，不走邀請（ADR-0005）。
    CONSTRAINT invitations_role_can_login CHECK (role <> 'staff'),
    CONSTRAINT invitations_display_name_not_blank CHECK (btrim(display_name) <> '')
);

ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;

CREATE POLICY brand_isolation ON invitations TO takotable_app
    USING (brand_id = current_brand_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON invitations TO takotable_app;

CREATE TABLE invitation_locations (
    brand_id      uuid NOT NULL REFERENCES brands (id),
    invitation_id uuid NOT NULL,
    location_id   uuid NOT NULL,

    PRIMARY KEY (brand_id, invitation_id, location_id),
    FOREIGN KEY (brand_id, invitation_id) REFERENCES invitations (brand_id, id) ON DELETE CASCADE,
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id)
);

ALTER TABLE invitation_locations ENABLE ROW LEVEL SECURITY;

CREATE POLICY brand_isolation ON invitation_locations TO takotable_app
    USING (brand_id = current_brand_id());

GRANT SELECT, INSERT ON invitation_locations TO takotable_app;

-- ---- 稽核紀錄 ----

CREATE TABLE audit_logs (
    id              uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id        uuid        NOT NULL REFERENCES brands (id),
    -- 不設外鍵，並且另外記下當時的名稱：成員被移除後，紀錄仍然要看得出是誰做的。
    actor_member_id uuid        NOT NULL,
    actor_name      text        NOT NULL,
    action          text        NOT NULL,
    detail          jsonb       NOT NULL DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT audit_logs_action_not_blank CHECK (btrim(action) <> '')
);

-- id 是 uuidv7，依 id 排序就是依時間排序。
CREATE INDEX audit_logs_by_brand ON audit_logs (brand_id, id DESC);

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;

CREATE POLICY brand_isolation ON audit_logs TO takotable_app
    USING (brand_id = current_brand_id());

-- 只能新增與讀取：API 就算有漏洞，也改不掉、刪不掉已經寫下的紀錄。
GRANT SELECT, INSERT ON audit_logs TO takotable_app;

-- +goose Down

DROP TABLE audit_logs;
DROP TABLE invitation_locations;
DROP TABLE invitations;
