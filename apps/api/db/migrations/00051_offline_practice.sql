-- 離線收銀機上次練習的時間（S19-5）。練習的內容只在那一台，不會上傳。

-- +goose Up

ALTER TABLE devices ADD COLUMN practiced_at timestamptz;

-- +goose Down

ALTER TABLE devices DROP COLUMN practiced_at;
