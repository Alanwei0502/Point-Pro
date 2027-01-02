-- 候位：客滿時在店裡等空桌的客人。入座後就是來客，候位只記到那時候。

-- +goose Up

CREATE TABLE waitlist_entries (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid        NOT NULL REFERENCES brands (id),
    location_id uuid        NOT NULL,
    -- 由送出時的識別碼推導；重送時用它認出是同一組。
    token_hash  bytea       NOT NULL UNIQUE,
    number      integer     NOT NULL,
    party_size  integer     NOT NULL,
    guest_name  text        NOT NULL,
    guest_phone text        NOT NULL DEFAULT '',
    called_at   timestamptz,
    -- 入座、移除或取消，都不再候位。
    closed_at   timestamptz,
    -- 入座之後的來客。
    visit_id    uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),

    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, visit_id) REFERENCES visits (brand_id, id),
    CONSTRAINT waitlist_entries_party_size CHECK (party_size BETWEEN 1 AND 50),
    CONSTRAINT waitlist_entries_seated CHECK (visit_id IS NULL OR closed_at IS NOT NULL),
    -- 稱呼與電話只在等的時候用得到，結束就要清掉。
    CONSTRAINT waitlist_entries_closed_without_personal_data
        CHECK (closed_at IS NULL OR (guest_name = '' AND guest_phone = ''))
);

-- 清單與取號都只看最近的。
CREATE INDEX waitlist_entries_recent ON waitlist_entries (brand_id, location_id, created_at);
-- 每天清掉忘記處理的，已經結束的不在索引裡。
CREATE INDEX waitlist_entries_open ON waitlist_entries (created_at) WHERE closed_at IS NULL;

ALTER TABLE waitlist_entries ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON waitlist_entries TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (called_at, closed_at, visit_id, guest_name, guest_phone) ON waitlist_entries TO takotable_app;

-- 結束忘記處理的候位並清除個資，做法和 anonymize_reservations 相同。
-- +goose StatementBegin
CREATE FUNCTION close_stale_waitlist(created_before timestamptz) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
AS $$
DECLARE
    affected bigint;
BEGIN
    -- 就算傳錯參數，也不會清掉還在等的客人。
    IF created_before > now() - interval '6 hours' THEN
        RAISE EXCEPTION 'created_before is too recent';
    END IF;
    UPDATE waitlist_entries SET closed_at = now(), guest_name = '', guest_phone = ''
    WHERE created_at < created_before AND closed_at IS NULL;
    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION close_stale_waitlist(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION close_stale_waitlist(timestamptz) TO takotable_app;

-- +goose Down

DROP FUNCTION close_stale_waitlist(timestamptz);
DROP TABLE waitlist_entries;
