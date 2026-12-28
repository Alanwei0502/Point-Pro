-- 信用卡付款：店員自己在刷卡機上收款，系統只記錄付款方式，沒有和刷卡機連線。

-- +goose Up

ALTER TYPE payment_method ADD VALUE 'card';

-- +goose Down

-- enum 的值不能單獨移除，要換一個新的型別。已經有信用卡帳單時會失敗，不會默默改掉付款方式。
ALTER TYPE payment_method RENAME TO payment_method_old;
CREATE TYPE payment_method AS ENUM ('cash', 'line_pay');
ALTER TABLE bills ALTER COLUMN method TYPE payment_method USING method::text::payment_method;
DROP TYPE payment_method_old;
