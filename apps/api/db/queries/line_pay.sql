-- name: GetLinePayAccount :one
-- 門市目前使用的商家帳戶。
SELECT id, channel_id, channel_secret FROM line_pay_accounts
WHERE location_id = @location_id AND removed_at IS NULL;

-- name: CreateLinePayAccount :exec
INSERT INTO line_pay_accounts (brand_id, location_id, channel_id, channel_secret)
VALUES (@brand_id, @location_id, @channel_id, @channel_secret);

-- name: UpdateLinePaySecret :exec
UPDATE line_pay_accounts SET channel_secret = @channel_secret WHERE id = @id;

-- name: RemoveLinePayAccount :execrows
UPDATE line_pay_accounts SET removed_at = now() WHERE location_id = @location_id AND removed_at IS NULL;

-- name: CreateLinePayment :exec
INSERT INTO line_payments (id, brand_id, location_id, account_id, visit_id, order_id, takeout_id, token_hash, transaction_id, total, cashier)
VALUES (@id, @brand_id, @location_id, @account_id, @visit_id, @order_id, @takeout_id, @token_hash, @transaction_id, @total, @cashier);

-- name: FindLinePayment :one
SELECT id FROM line_payments WHERE token_hash = @token_hash;

-- name: GetLinePayment :one
SELECT sqlc.embed(p), a.channel_id, a.channel_secret, l.name AS location_name, b.name AS brand_name,
       (b.suspended_at IS NOT NULL)::boolean AS suspended
FROM line_payments p
JOIN line_pay_accounts a ON a.brand_id = p.brand_id AND a.id = p.account_id
JOIN locations l ON l.brand_id = p.brand_id AND l.id = p.location_id
JOIN brands b ON b.id = p.brand_id
WHERE p.id = @id;

-- name: SetLinePaymentStatus :exec
UPDATE line_payments SET status = @status, bill_id = COALESCE(sqlc.narg(bill_id), bill_id), updated_at = now()
WHERE id = @id;

-- name: StartRefund :one
-- 帳單是用 LINE Pay 付的才會有結果。
UPDATE line_payments SET status = 'refunding', updated_at = now()
WHERE bill_id = @bill_id AND status = 'paid'
RETURNING id;

-- name: UnsettledLinePayments :many
SELECT brand_id::uuid AS brand_id, id::uuid AS id FROM unsettled_line_payments(@stale_before);
