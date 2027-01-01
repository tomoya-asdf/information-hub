-- +goose Up
ALTER TABLE collections ADD COLUMN display_order integer;
ALTER TABLE resources ADD COLUMN display_order integer;

-- +goose Down
ALTER TABLE resources DROP COLUMN display_order;
ALTER TABLE collections DROP COLUMN display_order;
