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

-- name: PhoneIsWaiting :one
-- 電話只有符號時 key 是空的，不能和沒留電話的人當成同一支。
SELECT EXISTS (
    SELECT 1 FROM waitlist_entries
    WHERE location_id = @location_id AND created_at > @since AND closed_at IS NULL
      AND phone_key <> '' AND phone_key = right(regexp_replace(@phone::text, '[^0-9]', '', 'g'), 9)
);

-- name: GetWaitlistProgress :one
-- 客人自己的進度。ahead 是比自己早登記、還在等的組數。
SELECT e.id, e.location_id, e.number, e.party_size, e.called_at, e.visit_id,
       (e.closed_at IS NULL AND e.created_at > @since)::boolean AS waiting,
       b.name AS brand_name, l.name AS location_name, l.slug AS location_slug,
       (SELECT count(*) FROM waitlist_entries o
        WHERE o.location_id = e.location_id AND o.created_at > @since AND o.closed_at IS NULL AND o.number < e.number) AS ahead
FROM waitlist_entries e
JOIN locations l ON l.brand_id = e.brand_id AND l.id = e.location_id
JOIN brands b ON b.id = e.brand_id
WHERE e.token_hash = @token_hash;

-- name: CountWaitlist :one
SELECT count(*) FROM waitlist_entries WHERE location_id = @location_id AND created_at > @since AND closed_at IS NULL;

-- name: SetGuestWaitlist :execrows
-- 沒有改變就是 0 筆，不用再寫一次操作紀錄。
UPDATE locations SET guest_waitlist_open = @open, updated_at = now() WHERE id = @id AND guest_waitlist_open <> @open;
