-- name: Ping :one
-- /readyz 用來確認資料庫連得上。
SELECT 1::int AS ok;
