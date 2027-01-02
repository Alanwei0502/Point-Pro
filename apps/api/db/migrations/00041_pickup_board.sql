-- 外帶叫號：做好的外帶在店裡的看板上叫號，顧客取餐後才離開。

-- +goose Up

-- 預設關閉：沒有用看板的店，店員點的外帶不用多按一次「已取餐」。
ALTER TABLE locations ADD COLUMN pickup_board_enabled boolean NOT NULL DEFAULT false;

-- +goose Down

ALTER TABLE locations DROP COLUMN pickup_board_enabled;
