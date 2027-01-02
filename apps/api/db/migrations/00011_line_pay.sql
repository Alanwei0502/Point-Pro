-- LINE Pay（切片 8）。

-- +goose Up

ALTER TYPE payment_method ADD VALUE 'line_pay';

-- 顧客自己用手機付款時沒有收款的成員。
ALTER TABLE bills ALTER COLUMN cashier DROP NOT NULL;

-- 門市自己的 LINE Pay 商家帳戶。換帳戶時舊的保留下來，之前的付款才退得了款。
CREATE TABLE line_pay_accounts (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id       uuid        NOT NULL REFERENCES brands (id),
    location_id    uuid        NOT NULL,
    channel_id     text        NOT NULL,
    -- 用 API 的金鑰加密過（internal/platform/secretbox），資料庫外洩也拿不到內容。
    channel_secret bytea       NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    removed_at     timestamptz,

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    CONSTRAINT line_pay_accounts_channel_not_blank CHECK (btrim(channel_id) <> '')
);
CREATE UNIQUE INDEX line_pay_accounts_live ON line_pay_accounts (brand_id, location_id) WHERE removed_at IS NULL;

ALTER TABLE line_pay_accounts ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON line_pay_accounts TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (channel_secret, removed_at) ON line_pay_accounts TO takotable_app;

-- pending：等顧客在 LINE Pay 授權，還沒扣款。
-- confirming：正在請 LINE Pay 扣款，結果還不知道；這段期間不能改訂單，也不能用其他方式結帳。
-- paid：已扣款，帳單成立。failed：沒有扣款。
-- refunding / refunded：帳單作廢，退款處理中／已退款。
CREATE TYPE line_payment_status AS ENUM ('pending', 'confirming', 'paid', 'failed', 'refunding', 'refunded');

-- 一次 LINE Pay 付款。帳單只在付清時成立，所以進行中的付款放在這裡。
CREATE TABLE line_payments (
    id             uuid                PRIMARY KEY,
    brand_id       uuid                NOT NULL REFERENCES brands (id),
    location_id    uuid                NOT NULL,
    account_id     uuid                NOT NULL,
    visit_id       uuid,
    order_id       uuid,
    bill_id        uuid,
    token_hash     bytea               NOT NULL UNIQUE,
    -- LINE Pay 的交易編號，19 位數。
    transaction_id bigint              NOT NULL,
    total          integer             NOT NULL,
    cashier        text,
    status         line_payment_status NOT NULL DEFAULT 'pending',
    created_at     timestamptz         NOT NULL DEFAULT now(),
    updated_at     timestamptz         NOT NULL DEFAULT now(),

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, account_id) REFERENCES line_pay_accounts (brand_id, id),
    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id),
    FOREIGN KEY (brand_id, order_id) REFERENCES orders (brand_id, id),
    FOREIGN KEY (bill_id) REFERENCES bills (id),
    CONSTRAINT line_payments_one_subject CHECK (num_nonnulls(visit_id, order_id) = 1),
    CONSTRAINT line_payments_total CHECK (total > 0),
    CONSTRAINT line_payments_bill CHECK ((bill_id IS NOT NULL) = (status IN ('paid', 'refunding', 'refunded')))
);
-- 同一桌或同一張外帶訂單一次只能有一筆在扣款。
CREATE UNIQUE INDEX line_payments_confirming_visit ON line_payments (brand_id, visit_id) WHERE status = 'confirming';
CREATE UNIQUE INDEX line_payments_confirming_order ON line_payments (brand_id, order_id) WHERE status = 'confirming';
CREATE UNIQUE INDEX line_payments_by_bill ON line_payments (bill_id);
CREATE INDEX line_payments_unsettled ON line_payments (updated_at) WHERE status IN ('confirming', 'refunding');

ALTER TABLE line_payments ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON line_payments TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (status, bill_id, updated_at) ON line_payments TO takotable_app;

-- 找出所有品牌中結果還不確定的付款與退款。只回傳 ID，處理時仍然要進入該品牌（RLS）。
-- 停用的品牌不能寫入，等重新啟用後再處理。
-- +goose StatementBegin
CREATE FUNCTION unsettled_line_payments(stale_before timestamptz) RETURNS TABLE (brand_id uuid, id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
    SELECT p.brand_id, p.id
    FROM line_payments p
    JOIN brands b ON b.id = p.brand_id
    WHERE p.status IN ('confirming', 'refunding') AND p.updated_at < stale_before AND b.suspended_at IS NULL
    ORDER BY p.updated_at
    LIMIT 100;
$$;
-- +goose StatementEnd

-- +goose Down

DROP FUNCTION unsettled_line_payments(timestamptz);
DROP TABLE line_payments;
DROP TYPE line_payment_status;
DROP TABLE line_pay_accounts;
UPDATE bills SET cashier = '' WHERE cashier IS NULL;
ALTER TABLE bills ALTER COLUMN cashier SET NOT NULL;
-- enum 的值不能單獨移除，要換一個新的型別。已經有 LINE Pay 帳單時會失敗，不會默默改掉付款方式。
ALTER TYPE payment_method RENAME TO payment_method_old;
CREATE TYPE payment_method AS ENUM ('cash');
ALTER TABLE bills ALTER COLUMN method TYPE payment_method USING method::text::payment_method;
DROP TYPE payment_method_old;
