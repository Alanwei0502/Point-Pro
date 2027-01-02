-- 登入後還沒選品牌時，要先知道這個人屬於哪些品牌；但 RLS 在沒有設定品牌時查不到任何資料。
--
-- view 預設用擁有者（跑 migration 的帳號）的權限讀取底下的資料表，不受 RLS 限制。
-- 只開這一個入口、只看得到 app.user_sub 自己的資料，比另外加一條「可以看到自己的成員資料」的
-- policy 範圍更小：policy 會套用到所有查詢，之後寫每一個查詢都要記得它的存在。

-- +goose Up

CREATE VIEW my_memberships AS
SELECT b.id   AS brand_id,
       b.slug AS brand_slug,
       b.name AS brand_name,
       m.id   AS member_id,
       m.role,
       m.display_name
FROM members m
JOIN brands b ON b.id = m.brand_id
-- 沒有設定時是 NULL 或空字串，兩者都不會等於任何 cognito_sub（資料表不允許空字串）。
WHERE m.cognito_sub = current_setting('app.user_sub', true);

GRANT SELECT ON my_memberships TO takotable_app;

-- 用登入的人反查成員資料。既有的 UNIQUE (brand_id, cognito_sub) 以 brand_id 開頭，幫不上忙。
CREATE INDEX members_by_cognito_sub ON members (cognito_sub) WHERE cognito_sub IS NOT NULL;

-- +goose Down

DROP INDEX members_by_cognito_sub;
DROP VIEW my_memberships;
