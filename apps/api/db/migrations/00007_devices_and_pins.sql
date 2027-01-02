-- 門市裝置與 PIN（ADR-0005 的第二層）：店長綁定裝置，成員用員工編號與 PIN 在裝置上操作。

-- +goose Up

ALTER TABLE members
    ADD COLUMN employee_number  text,
    -- argon2id 的雜湊值，內含參數與 salt。
    ADD COLUMN pin_hash         text,
    ADD COLUMN pin_failures     integer NOT NULL DEFAULT 0,
    ADD COLUMN pin_locked_until timestamptz,
    ADD CONSTRAINT members_employee_number_key UNIQUE (brand_id, employee_number),
    ADD CONSTRAINT members_employee_number_format CHECK (employee_number ~ '^[0-9]{1,6}$'),
    ADD CONSTRAINT members_pin_with_number CHECK ((employee_number IS NULL) = (pin_hash IS NULL)),
    -- 店員只能用 PIN 操作，所以一定要有；管理者與店長需要在裝置上操作時才設定。
    ADD CONSTRAINT members_staff_has_pin CHECK (role <> 'staff' OR pin_hash IS NOT NULL);

CREATE TABLE devices (
    id                  uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id            uuid        NOT NULL REFERENCES brands (id),
    location_id         uuid        NOT NULL,
    name                text        NOT NULL,
    token_hash          bytea       NOT NULL UNIQUE,
    created_at          timestamptz NOT NULL DEFAULT now(),
    last_used_at        timestamptz,
    revoked_at          timestamptz,

    -- 目前在這台裝置上操作的人。一台裝置同時只有一位，換人時直接覆蓋，前一位的憑證就失效。
    operator_id         uuid,
    operator_token_hash bytea       UNIQUE,
    operator_expires_at timestamptz,

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    -- 成員被移除時只清掉操作者，不能連 brand_id 一起變成 NULL，所以要指定欄位。
    FOREIGN KEY (brand_id, operator_id) REFERENCES members (brand_id, id) ON DELETE SET NULL (operator_id),
    CONSTRAINT devices_name_not_blank CHECK (btrim(name) <> '')
);

CREATE INDEX devices_by_location ON devices (brand_id, location_id);
CREATE INDEX devices_by_operator ON devices (brand_id, operator_id);

ALTER TABLE devices ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON devices TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE ON devices TO takotable_app;

-- +goose Down

DROP TABLE devices;
ALTER TABLE members
    DROP COLUMN employee_number,
    DROP COLUMN pin_hash,
    DROP COLUMN pin_failures,
    DROP COLUMN pin_locked_until;
