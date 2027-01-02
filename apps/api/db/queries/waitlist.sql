-- 每個查詢的 since 都是 waitlist.Expiry 之前：更早的是打烊時忘了處理的，當作已經結束。

-- name: ListWaitlist :many
SELECT * FROM waitlist_entries
WHERE location_id = @location_id AND created_at > @since AND closed_at IS NULL
ORDER BY number;

-- name: FindWaitlistEntry :one
SELECT * FROM waitlist_entries WHERE token_hash = @token_hash;

-- name: JoinWaitlist :one
-- 要先用 LockLocation 鎖住門市，號碼才不會重複。
INSERT INTO waitlist_entries (brand_id, location_id, token_hash, number, party_size, guest_name, guest_phone)
SELECT @brand_id, @location_id, @token_hash, COALESCE(max(w.number), 0) + 1, @party_size, @guest_name, @guest_phone
FROM waitlist_entries w WHERE w.location_id = @location_id AND w.created_at > @since
RETURNING *;

-- name: CallWaitlistEntry :execrows
UPDATE waitlist_entries SET called_at = now()
WHERE id = @id AND location_id = @location_id AND created_at > @since AND closed_at IS NULL;

-- name: CloseWaitlistEntry :execrows
UPDATE waitlist_entries SET closed_at = now(), guest_name = '', guest_phone = ''
WHERE id = @id AND location_id = @location_id AND created_at > @since AND closed_at IS NULL;

-- name: SetWaitlistVisit :exec
UPDATE waitlist_entries SET visit_id = @visit_id::uuid WHERE id = @id;

-- name: WaitlistEntryExists :one
SELECT EXISTS (SELECT 1 FROM waitlist_entries WHERE id = @id AND location_id = @location_id);

-- name: CloseStaleWaitlist :one
SELECT close_stale_waitlist(@created_before);
