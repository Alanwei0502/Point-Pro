-- +goose Up

ALTER TABLE dining_tables ADD COLUMN online_bookable boolean NOT NULL DEFAULT true;

-- +goose Down

ALTER TABLE dining_tables DROP COLUMN online_bookable;
