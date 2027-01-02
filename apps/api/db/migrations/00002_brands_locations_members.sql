-- 品牌、門市、成員，以及多租戶隔離的基礎（ADR-0008）。
--
-- 之後每張業務資料表都照這裡的寫法：
--   1. 有 brand_id，索引以 brand_id 開頭
--   2. 參照其他業務資料表時用 (brand_id, xxx_id) 複合外鍵
--   3. ENABLE ROW LEVEL SECURITY，加上比對 current_brand_id() 的 policy
--   4. 只授予 takotable_app 用得到的權限

-- +goose Up

-- API 使用的角色：不擁有資料表，RLS 才會生效。
-- 這裡只建立角色與權限，不設密碼、不能登入，因為 migration 會公開在 repo 裡。
-- 角色屬於整個資料庫伺服器而不是單一資料庫，所以可能已經存在。
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'takotable_app') THEN
        CREATE ROLE takotable_app NOLOGIN;
    END IF;
END
$$;
-- +goose StatementEnd

-- 這個交易目前的品牌，由 API 用 set_config('app.brand_id', ..., true) 設定。
-- 沒有設定時回傳 NULL，policy 的比對不成立，查不到任何資料。
-- 要用 NULLIF：同一條連線設定過一次之後，交易結束時的值是空字串而不是 NULL。
CREATE FUNCTION current_brand_id() RETURNS uuid
    LANGUAGE sql STABLE
    RETURN NULLIF(current_setting('app.brand_id', true), '')::uuid;

-- ---- 品牌 ----

CREATE TABLE brands (
    -- uuidv7 開頭是時間，新的資料會寫在索引尾端，比隨機的 v4 有效率。
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    slug       text        NOT NULL UNIQUE,
    name       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT brands_slug_format CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) BETWEEN 3 AND 30),
    CONSTRAINT brands_name_not_blank CHECK (btrim(name) <> '')
);

ALTER TABLE brands ENABLE ROW LEVEL SECURITY;

-- 只寫 USING 時，INSERT 與 UPDATE 後的新資料也會用同一個條件檢查。
CREATE POLICY brand_isolation ON brands TO takotable_app
    USING (id = current_brand_id());

GRANT SELECT, INSERT, UPDATE ON brands TO takotable_app;

-- ---- 門市 ----

CREATE TABLE locations (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id   uuid        NOT NULL REFERENCES brands (id),
    slug       text        NOT NULL,
    name       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, slug),
    -- id 本身已經唯一；多這一組是讓其他資料表可以用 (brand_id, location_id) 參照。
    UNIQUE (brand_id, id),
    CONSTRAINT locations_slug_format CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) BETWEEN 3 AND 30),
    CONSTRAINT locations_name_not_blank CHECK (btrim(name) <> '')
);

ALTER TABLE locations ENABLE ROW LEVEL SECURITY;

CREATE POLICY brand_isolation ON locations TO takotable_app
    USING (brand_id = current_brand_id());

GRANT SELECT, INSERT, UPDATE ON locations TO takotable_app;

-- ---- 成員 ----

CREATE TYPE member_role AS ENUM ('admin', 'manager', 'staff');

CREATE TABLE members (
    id           uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id     uuid        NOT NULL REFERENCES brands (id),
    -- Cognito 的使用者 ID。同一個人可以是多個品牌的成員，所以只在品牌內唯一。
    cognito_sub  text,
    role         member_role NOT NULL,
    display_name text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, cognito_sub),
    UNIQUE (brand_id, id),
    -- 管理者與店長用 Cognito 登入；店員沒有 Cognito 帳號，只在門市裝置上用 PIN（ADR-0005）。
    CONSTRAINT members_cognito_sub_by_role CHECK ((role = 'staff') = (cognito_sub IS NULL)),
    CONSTRAINT members_cognito_sub_not_blank CHECK (cognito_sub <> ''),
    CONSTRAINT members_display_name_not_blank CHECK (btrim(display_name) <> '')
);

ALTER TABLE members ENABLE ROW LEVEL SECURITY;

CREATE POLICY brand_isolation ON members TO takotable_app
    USING (brand_id = current_brand_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON members TO takotable_app;

-- ---- 成員被指派的門市 ----

CREATE TABLE member_locations (
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    member_id   uuid        NOT NULL,
    location_id uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (brand_id, member_id, location_id),
    -- 檢查外鍵時會略過 RLS。帶上 brand_id，成員與門市才一定屬於同一個品牌。
    FOREIGN KEY (brand_id, member_id) REFERENCES members (brand_id, id) ON DELETE CASCADE,
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id)
);

-- 由門市反查成員時使用；主鍵的順序是先成員再門市，幫不上忙。
CREATE INDEX member_locations_by_location ON member_locations (brand_id, location_id);

ALTER TABLE member_locations ENABLE ROW LEVEL SECURITY;

CREATE POLICY brand_isolation ON member_locations TO takotable_app
    USING (brand_id = current_brand_id());

GRANT SELECT, INSERT, DELETE ON member_locations TO takotable_app;

-- +goose Down

-- 保留 takotable_app：同一台伺服器的其他資料庫可能也在用，而且 Up 可以重複執行。
DROP TABLE member_locations;
DROP TABLE members;
DROP TYPE member_role;
DROP TABLE locations;
DROP TABLE brands;
DROP FUNCTION current_brand_id();
