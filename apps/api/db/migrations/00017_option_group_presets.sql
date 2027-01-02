-- 常用選項群組：品牌預先設定好的範本，編輯餐點時複製一份到餐點上。

-- +goose Up

CREATE TABLE option_group_presets (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    brand_id   uuid        NOT NULL REFERENCES brands (id),
    name       text        NOT NULL,
    min_select integer     NOT NULL,
    max_select integer     NOT NULL,
    -- [{"name": "小辣", "priceDelta": 0}]。只會整組複製，不會單獨參照其中一個選項，所以不另外開一張表。
    options    jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    -- 選用時只看得到名稱，同名就分不出來。
    CONSTRAINT option_group_presets_name_key UNIQUE (brand_id, name),
    CONSTRAINT option_group_presets_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT option_group_presets_select_range CHECK (
        min_select >= 0 AND max_select >= 1 AND min_select <= max_select
        AND max_select <= jsonb_array_length(options))
);

ALTER TABLE option_group_presets ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON option_group_presets TO takotable_app
    USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON option_group_presets TO takotable_app;

-- +goose Down

DROP TABLE option_group_presets;
