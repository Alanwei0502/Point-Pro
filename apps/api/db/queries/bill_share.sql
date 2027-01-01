-- name: CreateBillShare :one
INSERT INTO bill_shares (brand_id, visit_id, number, parts, discount, service_charge, total)
VALUES (@brand_id, @visit_id, @number, @parts, @discount, @service_charge, @total)
RETURNING id;

-- name: AddBillShareItem :exec
INSERT INTO bill_share_items (brand_id, share_id, order_item_id, quantity) VALUES (@brand_id, @share_id, @order_item_id, @quantity);

-- name: ListBillShares :many
-- 目前的拆法。
SELECT s.id, s.number, s.discount, s.service_charge, s.total, EXISTS (
    SELECT 1 FROM bills b WHERE b.brand_id = s.brand_id AND b.visit_id = s.visit_id AND b.share_id = s.id AND b.voided_at IS NULL
) AS paid
FROM bill_shares s WHERE s.visit_id = @visit_id AND s.removed_at IS NULL
ORDER BY s.number;

-- name: ListBillShareItems :many
SELECT share_id, order_item_id, quantity FROM bill_share_items WHERE share_id = ANY(@share_ids::uuid[]) ORDER BY order_item_id;

-- name: RemoveBillShares :exec
-- 要先確認沒有收過錢。
UPDATE bill_shares SET removed_at = now() WHERE visit_id = @visit_id AND removed_at IS NULL;
