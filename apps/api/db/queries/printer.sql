-- name: ListPrinters :many
-- 出單機超過 2 分鐘沒有詢問就是離線。剛新增、還沒連線過的，從新增的時間開始算。
SELECT id, name, polled_at, problem, substitute_id,
       (COALESCE(polled_at, created_at) < now() - interval '2 minutes')::boolean AS offline
FROM printers
WHERE location_id = @location_id AND revoked_at IS NULL
ORDER BY id;

-- name: LockPrinters :many
-- NO KEY：加入列印工作只確認出單機存在，送出訂單不用等出單機的請求結束。
SELECT id, substitute_id FROM printers WHERE location_id = @location_id AND revoked_at IS NULL ORDER BY id FOR NO KEY UPDATE;

-- name: CreatePrinter :exec
INSERT INTO printers (brand_id, location_id, name, token_hash) VALUES (@brand_id, @location_id, @name, @token_hash);

-- name: UpdatePrinter :exec
UPDATE printers SET name = @name, substitute_id = @substitute_id WHERE id = @id;

-- name: RevokePrinter :one
UPDATE printers SET revoked_at = now() WHERE id = @id AND location_id = @location_id AND revoked_at IS NULL RETURNING name;

-- name: ReleaseSubstitute :exec
-- 代印的那一台被移除時，原本的工作回到自己的出單機。
UPDATE printers SET substitute_id = NULL WHERE location_id = @location_id AND substitute_id = @id::uuid;

-- name: LockPrinterByToken :one
SELECT id, brand_id, location_id, problem,
       (COALESCE(polled_at, created_at) < now() - interval '2 minutes')::boolean AS offline
FROM printers WHERE token_hash = @token_hash AND revoked_at IS NULL
FOR NO KEY UPDATE;

-- name: RecordPoll :exec
UPDATE printers SET polled_at = now(), problem = @problem WHERE id = @id;

-- name: CreatePrintJob :exec
INSERT INTO print_jobs (brand_id, printer_id, content, opens_drawer, visit_id)
VALUES (@brand_id, @printer_id, @content, @opens_drawer, sqlc.narg(visit_id));

-- name: NextPrintJob :one
-- 這一台接下來要印的：自己的（沒有交給別台代印時），以及由它代印的。
-- 超過一天的不再印，久沒開機的出單機才不會一次印出好幾天前的單子。
-- 客人離席後，點餐 QR code 已經失效，還沒印的也不再印。
-- 錢櫃只在 1 分鐘內、第一次取走時打開：太晚開，可能沒有人在旁邊；重送時再開，會多開一次。
SELECT j.id, j.printer_id, j.content, j.state, (j.opens_drawer AND j.state = 'waiting' AND j.created_at > now() - interval '1 minute')::boolean AS open_drawer
FROM print_jobs j
JOIN printers p ON p.brand_id = j.brand_id AND p.id = j.printer_id
WHERE COALESCE(p.substitute_id, p.id) = @printer_id::uuid AND p.revoked_at IS NULL
  AND j.finished_at IS NULL AND j.created_at > now() - interval '1 day'
  AND (j.content IS NOT NULL OR j.created_at > now() - interval '1 minute')
  AND NOT EXISTS (SELECT 1 FROM visits v WHERE v.brand_id = j.brand_id AND v.id = j.visit_id AND v.left_at IS NOT NULL)
ORDER BY j.id
LIMIT 1;

-- name: TakePrintJob :exec
UPDATE print_jobs SET state = 'taken', taken_by = @printer_id::uuid WHERE id = @id;

-- name: FinishPrintJob :execrows
-- 代印取消後才回報的也要算數，所以也看是誰取走的。
UPDATE print_jobs SET state = @state, content = NULL, finished_at = now()
WHERE id = @id AND finished_at IS NULL AND (printer_id = @printer_id::uuid OR taken_by = @printer_id::uuid);

-- name: GetReceiptPrinter :one
-- 印結帳明細、接著錢櫃的那一台。offline 看的是實際會印的那一台，代印時是代印的。
SELECT p.id, (COALESCE(actual.polled_at, actual.created_at) < now() - interval '2 minutes')::boolean AS offline
FROM locations l
JOIN printers p ON p.brand_id = l.brand_id AND p.id = l.receipt_printer_id AND p.revoked_at IS NULL
JOIN printers actual ON actual.brand_id = p.brand_id AND actual.id = COALESCE(p.substitute_id, p.id)
WHERE l.id = @location_id;

-- name: GetQRPrinter :one
-- 印點餐 QR code 的那一台，以及入座時要不要自動印。
SELECT p.id, l.prints_qr_on_seating
FROM locations l
JOIN printers p ON p.brand_id = l.brand_id AND p.id = l.qr_printer_id AND p.revoked_at IS NULL
WHERE l.id = @location_id;

-- name: SetCounterPrinting :exec
UPDATE locations
SET receipt_printer_id = sqlc.narg(receipt_printer_id), qr_printer_id = sqlc.narg(qr_printer_id),
    prints_qr_on_seating = @prints_qr_on_seating, updated_at = now()
WHERE id = @id;
