-- 拆帳：一桌客人分開付，每一份是一張獨立的帳單。

-- +goose Up

-- 拆帳的一份。金額在拆的時候就算好，所有份加起來等於整桌的應付金額。
-- 取消拆帳時填 removed_at，不刪除：作廢過的帳單還會參照。
CREATE TABLE bill_shares (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id       uuid        NOT NULL REFERENCES brands (id),
    visit_id       uuid        NOT NULL,
    -- 第幾份、總共幾份，顯示成 1／3。
    number         integer     NOT NULL,
    parts          integer     NOT NULL,
    discount       integer     NOT NULL,
    service_charge integer     NOT NULL,
    total          integer     NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    removed_at     timestamptz,

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id),
    CONSTRAINT bill_shares_number CHECK (parts BETWEEN 2 AND 20 AND number BETWEEN 1 AND parts),
    CONSTRAINT bill_shares_total CHECK (total > 0 OR (total = 0 AND discount > 0)),
    CONSTRAINT bill_shares_service_charge CHECK (service_charge BETWEEN 0 AND total),
    CONSTRAINT bill_shares_discount CHECK (discount >= 0)
);
-- 一組來客同時只有一種拆法。
CREATE UNIQUE INDEX bill_shares_live ON bill_shares (brand_id, visit_id, number) WHERE removed_at IS NULL;

ALTER TABLE bill_shares ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON bill_shares TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (removed_at) ON bill_shares TO takotable_app;

-- 依品項拆的時候，這一份包含哪些餐點、各幾份。均分的沒有。
CREATE TABLE bill_share_items (
    brand_id      uuid    NOT NULL REFERENCES brands (id),
    share_id      uuid    NOT NULL,
    order_item_id uuid    NOT NULL REFERENCES order_items (id),
    quantity      integer NOT NULL,

    PRIMARY KEY (share_id, order_item_id),
    FOREIGN KEY (brand_id, share_id) REFERENCES bill_shares (brand_id, id),
    CONSTRAINT bill_share_items_quantity CHECK (quantity > 0)
);

ALTER TABLE bill_share_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON bill_share_items TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT ON bill_share_items TO takotable_app;

ALTER TABLE bills
    ADD COLUMN share_id uuid,
    ADD FOREIGN KEY (brand_id, share_id) REFERENCES bill_shares (brand_id, id),
    ADD CONSTRAINT bills_share CHECK (share_id IS NULL OR visit_id IS NOT NULL);

-- 沒有拆帳時整桌只能有一張有效的帳單，拆帳時每一份一張，重複按下結帳也不會收兩次錢。
DROP INDEX bills_live_by_visit;
CREATE UNIQUE INDEX bills_live_by_visit ON bills (brand_id, visit_id, share_id) NULLS NOT DISTINCT
    WHERE voided_at IS NULL AND visit_id IS NOT NULL;

-- 來客是否付清：有有效的帳單，而且沒有還沒付的那一份。
-- 所有地方都用這一個，不要自己查 bills：拆帳時有帳單不代表付清。
-- +goose StatementBegin
CREATE FUNCTION visit_paid(brand uuid, visit uuid) RETURNS boolean
    LANGUAGE sql STABLE
AS $$
    SELECT EXISTS (
        SELECT 1 FROM bills b WHERE b.brand_id = brand AND b.visit_id = visit AND b.voided_at IS NULL
    ) AND NOT EXISTS (
        SELECT 1 FROM bill_shares s
        WHERE s.brand_id = brand AND s.visit_id = visit AND s.removed_at IS NULL AND NOT EXISTS (
            SELECT 1 FROM bills b
            WHERE b.brand_id = brand AND b.visit_id = visit AND b.share_id = s.id AND b.voided_at IS NULL
        )
    );
$$;
-- +goose StatementEnd

-- +goose Down

DROP FUNCTION visit_paid(uuid, uuid);
-- 已經有拆帳付清的來客時會失敗，不會默默刪掉帳單。
DROP INDEX bills_live_by_visit;
CREATE UNIQUE INDEX bills_live_by_visit ON bills (brand_id, visit_id) WHERE voided_at IS NULL;
ALTER TABLE bills DROP COLUMN share_id;
DROP TABLE bill_share_items;
DROP TABLE bill_shares;
