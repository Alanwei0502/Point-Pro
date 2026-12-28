-- name: LockBrand :exec
-- 讓同一個品牌的成員異動排隊執行。檢查「至少一位管理者」之前要先呼叫，
-- 否則兩位管理者同時把對方降級時，各自都會以為還有另一位。新增門市檢查數量上限時也一樣。
SELECT id FROM brands WHERE id = @id FOR UPDATE;

-- name: CountAdmins :one
SELECT count(*) FROM members WHERE role = 'admin';

-- name: ListLoginMembers :many
-- 用 Cognito 登入的成員（管理者與店長），以及被指派的門市代稱。
SELECT m.id, m.role, m.display_name,
       ARRAY(
           SELECT l.slug FROM member_locations ml
           JOIN locations l ON l.brand_id = ml.brand_id AND l.id = ml.location_id
           WHERE ml.brand_id = m.brand_id AND ml.member_id = m.id
           ORDER BY l.slug
       )::text[] AS location_slugs
FROM members m
WHERE m.role <> 'staff'
ORDER BY m.role, m.display_name, m.id;

-- name: UpdateMember :exec
UPDATE members SET role = @role, display_name = @display_name, updated_at = now() WHERE id = @id;

-- name: DeleteMember :exec
DELETE FROM members WHERE id = @id;

-- name: ClearMemberLocations :exec
DELETE FROM member_locations WHERE member_id = @member_id;

-- name: AssignMemberLocations :execrows
INSERT INTO member_locations (brand_id, member_id, location_id)
SELECT l.brand_id, @member_id, l.id FROM locations l WHERE l.slug = ANY(@slugs::text[]);

-- name: CreateInvitation :one
INSERT INTO invitations (brand_id, token_hash, role, display_name, expires_at)
VALUES (@brand_id, @token_hash, @role, @display_name, now() + interval '7 days')
RETURNING *;

-- name: AssignInvitationLocations :execrows
INSERT INTO invitation_locations (brand_id, invitation_id, location_id)
SELECT l.brand_id, @invitation_id, l.id FROM locations l WHERE l.slug = ANY(@slugs::text[]);

-- name: ListPendingInvitations :many
SELECT i.id, i.role, i.display_name, i.expires_at,
       ARRAY(
           SELECT l.slug FROM invitation_locations il
           JOIN locations l ON l.brand_id = il.brand_id AND l.id = il.location_id
           WHERE il.brand_id = i.brand_id AND il.invitation_id = i.id
           ORDER BY l.slug
       )::text[] AS location_slugs
FROM invitations i
WHERE i.accepted_at IS NULL AND i.expires_at > now()
ORDER BY i.id DESC;

-- name: DeletePendingInvitation :one
DELETE FROM invitations WHERE id = @id AND accepted_at IS NULL
RETURNING display_name, role;

-- name: GetValidInvitation :one
SELECT i.role, i.display_name, b.name AS brand_name, b.slug AS brand_slug
FROM invitations i
JOIN brands b ON b.id = i.brand_id
WHERE i.token_hash = @token_hash AND i.accepted_at IS NULL AND i.expires_at > now();

-- name: AcceptInvitation :one
-- 檢查與標記在同一個 UPDATE 完成，兩個人同時使用同一個連結時只有一個會成功。
UPDATE invitations SET accepted_at = now()
WHERE token_hash = @token_hash AND accepted_at IS NULL AND expires_at > now()
RETURNING *;

-- name: CopyInvitationLocations :exec
INSERT INTO member_locations (brand_id, member_id, location_id)
SELECT il.brand_id, @member_id, il.location_id
FROM invitation_locations il WHERE il.invitation_id = @invitation_id;

-- name: GetBrandSlug :one
SELECT slug FROM brands WHERE id = @id;
