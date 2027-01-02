-- name: ListMyMemberships :many
-- 登入的人屬於哪些品牌。要在 database.AsUser 裡執行，不需要先設定目前的品牌。
SELECT brand_id, brand_slug, brand_name, member_id, role, display_name, suspended
FROM my_memberships
ORDER BY brand_name, brand_id;

-- name: ClaimLoginRemovals :many
SELECT claim_login_removals()::text AS cognito_sub;

-- name: FinishLoginRemoval :exec
SELECT finish_login_removal(@cognito_sub, @removed);
