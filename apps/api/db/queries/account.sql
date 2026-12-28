-- name: ListMyMemberships :many
-- 登入的人屬於哪些品牌。要在 database.AsUser 裡執行，不需要先設定目前的品牌。
SELECT brand_id, brand_slug, brand_name, member_id, role, display_name, suspended
FROM my_memberships
ORDER BY brand_name, brand_id;
