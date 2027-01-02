-- name: ListDevices :many
SELECT id, name, created_at, last_used_at, offline_register, practiced_at FROM devices
WHERE location_id = @location_id AND revoked_at IS NULL
ORDER BY id;

-- name: CreateDevice :exec
INSERT INTO devices (brand_id, location_id, name, token_hash) VALUES (@brand_id, @location_id, @name, @token_hash);

-- name: RevokeDevice :one
UPDATE devices SET revoked_at = now(), operator_id = NULL, operator_token_hash = NULL, offline_register = false
WHERE id = @id AND location_id = @location_id AND revoked_at IS NULL
RETURNING name;

-- name: GetDevice :one
SELECT d.id, d.brand_id, d.name, d.location_id, d.created_at, l.slug AS location_slug, l.name AS location_name,
       b.slug AS brand_slug, b.name AS brand_name, (b.suspended_at IS NOT NULL)::boolean AS suspended, l.pickup_board_enabled, d.offline_register,
       COALESCE(d.kitchen_seen_at < now() - interval '60 seconds', false)::boolean AS kitchen_missing
FROM devices d
JOIN locations l ON l.brand_id = d.brand_id AND l.id = d.location_id
JOIN brands b ON b.id = d.brand_id
WHERE d.token_hash = @token_hash AND d.revoked_at IS NULL;

-- name: SetOperator :exec
UPDATE devices
SET operator_id = @operator_id, operator_token_hash = @operator_token_hash,
    operator_expires_at = @operator_expires_at, last_used_at = now()
WHERE id = @id;

-- name: GetOperator :one
-- 操作憑證對應的成員與裝置。裝置被撤銷、過期或換人之後就查不到。
SELECT m.id, m.brand_id, m.role, m.display_name, b.slug AS brand_slug, b.name AS brand_name,
       d.id AS device_id, d.location_id
FROM devices d
JOIN members m ON m.brand_id = d.brand_id AND m.id = d.operator_id
JOIN brands b ON b.id = d.brand_id
WHERE d.operator_token_hash = @operator_token_hash AND d.operator_expires_at > now() AND d.revoked_at IS NULL;

-- name: ClearOperator :exec
UPDATE devices SET operator_id = NULL, operator_token_hash = NULL, operator_expires_at = NULL WHERE id = @id;

-- name: LockMemberForPIN :one
-- 鎖住這位成員：同時送出很多個 PIN 時要一個一個檢查，否則會來不及累計失敗次數。
SELECT m.id, m.role, m.display_name, m.pin_hash, m.pin_failures,
       (m.pin_locked_until IS NOT NULL AND m.pin_locked_until > now())::boolean AS locked,
       (m.role = 'admin' OR EXISTS (
           SELECT 1 FROM member_locations ml
           WHERE ml.brand_id = m.brand_id AND ml.member_id = m.id AND ml.location_id = @location_id
       ))::boolean AS allowed
FROM members m
WHERE m.employee_number = @employee_number
FOR UPDATE OF m;

-- name: RecordPINFailure :exec
UPDATE members
SET pin_failures = CASE WHEN pin_failures + 1 >= @max_failures::integer THEN 0 ELSE pin_failures + 1 END,
    pin_locked_until = CASE WHEN pin_failures + 1 >= @max_failures::integer THEN @locked_until::timestamptz ELSE NULL END
WHERE id = @id;

-- name: ResetPINFailures :exec
UPDATE members SET pin_failures = 0, pin_locked_until = NULL WHERE id = @id;

-- name: ListStaff :many
SELECT m.id, m.display_name, m.employee_number::text AS employee_number
FROM members m
JOIN member_locations ml ON ml.brand_id = m.brand_id AND ml.member_id = m.id
WHERE m.role = 'staff' AND ml.location_id = @location_id
ORDER BY m.display_name, m.id;

-- name: CreateStaff :one
INSERT INTO members (brand_id, role, display_name, employee_number, pin_hash)
VALUES (@brand_id, 'staff', @display_name, @employee_number::text, @pin_hash::text)
RETURNING id;

-- name: AssignMemberLocation :exec
INSERT INTO member_locations (brand_id, member_id, location_id) VALUES (@brand_id, @member_id, @location_id);

-- name: GetStaff :one
SELECT m.id, m.display_name FROM members m
JOIN member_locations ml ON ml.brand_id = m.brand_id AND ml.member_id = m.id
WHERE m.id = @id AND m.role = 'staff' AND ml.location_id = @location_id;

-- name: UpdateStaff :exec
UPDATE members SET display_name = @display_name, employee_number = @employee_number::text, updated_at = now()
WHERE id = @id;

-- name: SetPIN :exec
-- 重設 PIN 也會解除鎖定。
UPDATE members
SET employee_number = @employee_number::text, pin_hash = @pin_hash::text,
    pin_failures = 0, pin_locked_until = NULL, updated_at = now()
WHERE id = @id;

-- name: GetEmployeeNumber :one
SELECT employee_number FROM members WHERE id = @id;

-- name: ReportPresence :exec
-- 沒有說明在看哪一頁時（輸入 PIN 的畫面），kitchen_seen_at 停在原本的時間。
UPDATE devices
SET reported_at = now(), watching = @watching,
    kitchen_seen_at = CASE
        WHEN sqlc.narg(screen)::text = 'kitchen' AND @watching THEN now()
        WHEN sqlc.narg(screen)::text = 'other' THEN NULL
        ELSE kitchen_seen_at
    END
WHERE id = @id;

-- name: ListKitchenScreens :many
-- 和 IsLocationOffline 一樣，漏掉三次回報才算。沒有要做的餐點時不算，打烊後關掉平板是正常的；
-- 還沒到時間與已經取消的線上外帶，廚房本來就看不到。
SELECT d.id, d.name, (d.kitchen_seen_at < now() - interval '60 seconds' AND EXISTS (
    SELECT 1 FROM orders o
    JOIN order_items i ON i.brand_id = o.brand_id AND i.order_id = o.id
    WHERE o.location_id = d.location_id AND o.created_at > now() - interval '24 hours'
      AND i.served_quantity + i.cancelled_quantity < i.quantity
      AND NOT EXISTS (SELECT 1 FROM visits v WHERE v.brand_id = o.brand_id AND v.id = o.visit_id AND v.left_at IS NOT NULL)
      AND NOT EXISTS (SELECT 1 FROM online_takeouts n WHERE n.brand_id = o.brand_id AND n.order_id = o.id AND (n.start_at > now() OR n.cancelled_at IS NOT NULL))
))::boolean AS missing
FROM devices d
WHERE d.location_id = @location_id AND d.revoked_at IS NULL AND d.kitchen_seen_at IS NOT NULL
ORDER BY d.id;

-- name: DismissKitchenScreen :execrows
UPDATE devices SET kitchen_seen_at = NULL WHERE id = @id AND location_id = @location_id AND revoked_at IS NULL;

-- name: IsLocationOffline :one
-- 只看最近回報的那一台：它的畫面開著，卻超過 60 秒沒有下一次回報。
-- 裝置每 20 秒回報一次（網頁的 src/lib/presence.ts），漏掉三次才算。從來沒有回報過的門市不算離線。
SELECT COALESCE((
    SELECT d.watching AND d.reported_at < now() - interval '60 seconds'
    FROM devices d
    WHERE d.location_id = @location_id AND d.revoked_at IS NULL AND d.reported_at IS NOT NULL
    ORDER BY d.reported_at DESC
    LIMIT 1
), false)::boolean;
