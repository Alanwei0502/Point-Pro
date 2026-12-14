-- name: Ping :one
-- 確認資料庫連得上；之後 /healthz 回報資料庫狀態時使用。
SELECT 1::int AS ok;
