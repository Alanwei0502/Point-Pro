-- 第一個 migration 刻意留空：先把 goose 的流程（版本表、up / down）打通，
-- 第一張業務資料表在切片 1 加入（每張都要有 brand_id 與 RLS，見 ADR-0008）。

-- +goose Up

-- +goose Down
