-- +goose Up
-- +goose StatementBegin
-- Why there is no Quality letter or what held it at C, and the Price label with its sentence (ADR 0008).
ALTER TABLE company_ratings ADD COLUMN reason TEXT NOT NULL DEFAULT '';
ALTER TABLE company_ratings ADD COLUMN cap_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE company_ratings ADD COLUMN price_label TEXT NOT NULL DEFAULT '';
ALTER TABLE company_ratings ADD COLUMN price_text TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE company_ratings DROP COLUMN price_text;
ALTER TABLE company_ratings DROP COLUMN price_label;
ALTER TABLE company_ratings DROP COLUMN cap_reason;
ALTER TABLE company_ratings DROP COLUMN reason;
-- +goose StatementEnd
