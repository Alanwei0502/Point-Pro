-- name: NotifyLocationChanged :exec
-- 交易 commit 之後才會送出；同一個交易裡相同的通知只會送一次。
SELECT pg_notify('location_changed', CAST(@location_id::uuid AS text));

-- name: NotifyBrandChanged :exec
SELECT pg_notify('location_changed', id::text) FROM locations WHERE brand_id = @brand_id;
