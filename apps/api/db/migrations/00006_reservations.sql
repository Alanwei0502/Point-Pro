-- 訂位（切片 3）：營業規則、桌位、訂位，以及桌位的佔用時間。

-- +goose Up

-- 讓排除限制（EXCLUDE）可以同時比對 uuid 相等與時間範圍重疊。
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- ---- 營業規則 ----

ALTER TABLE locations
    ADD COLUMN timezone       text    NOT NULL DEFAULT 'Asia/Taipei',
    -- 每隔幾分鐘一個時段。
    ADD COLUMN slot_minutes   integer NOT NULL DEFAULT 30,
    -- 每組客人保留桌位的時間。
    ADD COLUMN dining_minutes integer NOT NULL DEFAULT 90,
    -- 最多可以提前幾天訂位。
    ADD COLUMN booking_days   integer NOT NULL DEFAULT 30,
    ADD CONSTRAINT locations_slot_minutes CHECK (slot_minutes IN (15, 30, 60)),
    ADD CONSTRAINT locations_dining_minutes CHECK (dining_minutes BETWEEN 30 AND 480),
    ADD CONSTRAINT locations_booking_days CHECK (booking_days BETWEEN 1 AND 365);

CREATE TABLE opening_hours (
    id          uuid     PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid     NOT NULL REFERENCES brands (id),
    location_id uuid     NOT NULL,
    -- 0 是星期日，和 Go 的 time.Weekday、PostgreSQL 的 dow 相同。
    weekday     smallint NOT NULL,
    -- 門市當地的時間，不含時區；換算成實際時間時才套用 locations.timezone。
    opens_at    time     NOT NULL,
    closes_at   time     NOT NULL,

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT opening_hours_weekday CHECK (weekday BETWEEN 0 AND 6),
    -- 不支援跨過午夜的營業時間。
    CONSTRAINT opening_hours_order CHECK (opens_at < closes_at)
);

CREATE INDEX opening_hours_by_location ON opening_hours (brand_id, location_id);

ALTER TABLE opening_hours ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON opening_hours TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, DELETE ON opening_hours TO takotable_app;

-- ---- 桌位 ----

CREATE TABLE dining_tables (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    location_id uuid        NOT NULL,
    name        text        NOT NULL,
    capacity    integer     NOT NULL,
    -- 移除的桌位只做記號：過去的訂位還參照著它。
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT dining_tables_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT dining_tables_capacity CHECK (capacity BETWEEN 1 AND 50)
);

-- 移除之後，同樣的桌號可以再次使用。
CREATE UNIQUE INDEX dining_tables_name_key ON dining_tables (brand_id, location_id, name)
    WHERE archived_at IS NULL;

ALTER TABLE dining_tables ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON dining_tables TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE ON dining_tables TO takotable_app;

-- ---- 訂位 ----

CREATE TYPE reservation_status AS ENUM ('confirmed', 'seated', 'cancelled', 'no_show');

CREATE TABLE reservations (
    id            uuid               PRIMARY KEY DEFAULT uuidv7(),
    brand_id      uuid               NOT NULL REFERENCES brands (id),
    location_id   uuid               NOT NULL,
    -- 確認信裡「查看與取消」連結的 token，只存雜湊值。
    token_hash    bytea              NOT NULL UNIQUE,
    status        reservation_status NOT NULL DEFAULT 'confirmed',
    starts_at     timestamptz        NOT NULL,
    ends_at       timestamptz        NOT NULL,
    party_size    integer            NOT NULL,
    guest_name    text               NOT NULL,
    guest_phone   text               NOT NULL,
    guest_email   text,
    note          text               NOT NULL DEFAULT '',
    created_at    timestamptz        NOT NULL DEFAULT now(),
    updated_at    timestamptz        NOT NULL DEFAULT now(),
    anonymized_at timestamptz,

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT reservations_period CHECK (starts_at < ends_at),
    CONSTRAINT reservations_party_size CHECK (party_size BETWEEN 1 AND 50)
);

CREATE INDEX reservations_by_time ON reservations (brand_id, location_id, starts_at);
-- 每天的匿名化排程用；已經處理過的不用再看。
CREATE INDEX reservations_to_anonymize ON reservations (ends_at) WHERE anonymized_at IS NULL;

ALTER TABLE reservations ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON reservations TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE ON reservations TO takotable_app;

-- 桌位在某段時間被誰佔用。取消或未到時刪除，桌位就會釋出。
CREATE TABLE table_holds (
    id             uuid      PRIMARY KEY DEFAULT uuidv7(),
    brand_id       uuid      NOT NULL REFERENCES brands (id),
    location_id    uuid      NOT NULL,
    table_id       uuid      NOT NULL,
    reservation_id uuid      NOT NULL,
    -- 包含開始、不包含結束（[)），所以 18:00 結束和 18:00 開始不算重疊。
    period         tstzrange NOT NULL,

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, table_id) REFERENCES dining_tables (brand_id, id),
    FOREIGN KEY (brand_id, reservation_id) REFERENCES reservations (brand_id, id),
    CONSTRAINT table_holds_period_not_empty CHECK (NOT isempty(period)),
    -- 同一張桌子的佔用時間不能重疊。程式有漏洞時，這裡是最後一道防線。
    CONSTRAINT table_holds_no_overlap EXCLUDE USING gist (table_id WITH =, period WITH &&)
);

CREATE INDEX table_holds_by_location ON table_holds (brand_id, location_id);
CREATE INDEX table_holds_by_reservation ON table_holds (brand_id, reservation_id);

ALTER TABLE table_holds ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON table_holds TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON table_holds TO takotable_app;

-- 清除已經結束很久的訂位的個資。排程要處理所有品牌，但 API 的角色一次只看得到一個品牌，
-- 所以用擁有者權限（SECURITY DEFINER）的函式：只能做這一件事，不用另外給 API 更大的權限。
-- +goose StatementBegin
CREATE FUNCTION anonymize_reservations(ended_before timestamptz) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    -- 固定 search_path，呼叫的人才不能用同名的資料表騙過這個函式。
    SET search_path = public, pg_temp
AS $$
DECLARE
    affected bigint;
BEGIN
    -- 就算傳錯參數，也不會清掉未滿 30 天的資料。
    IF ended_before > now() - interval '30 days' THEN
        RAISE EXCEPTION 'ended_before is too recent';
    END IF;
    UPDATE reservations
    SET guest_name = '', guest_phone = '', guest_email = NULL, note = '',
        anonymized_at = now(), updated_at = now()
    WHERE ends_at < ended_before AND anonymized_at IS NULL;
    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$;
-- +goose StatementEnd

-- 函式預設所有角色都能執行。
REVOKE EXECUTE ON FUNCTION anonymize_reservations(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION anonymize_reservations(timestamptz) TO takotable_app;

-- +goose Down

DROP FUNCTION anonymize_reservations(timestamptz);
DROP TABLE table_holds;
DROP TABLE reservations;
DROP TYPE reservation_status;
DROP TABLE dining_tables;
DROP TABLE opening_hours;
ALTER TABLE locations
    DROP COLUMN timezone,
    DROP COLUMN slot_minutes,
    DROP COLUMN dining_minutes,
    DROP COLUMN booking_days;
DROP EXTENSION btree_gist;
