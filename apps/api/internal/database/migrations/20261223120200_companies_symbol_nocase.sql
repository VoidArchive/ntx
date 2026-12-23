-- +goose Up
-- Lets a lookup by symbol ignore case without scanning the table.
CREATE INDEX idx_companies_symbol_nocase ON companies(symbol COLLATE NOCASE);

-- +goose Down
DROP INDEX idx_companies_symbol_nocase;
