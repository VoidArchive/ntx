-- +goose Up
-- +goose StatementBegin
-- Each lender's NPL and capital ratio from Nepal Rastra Bank's published tables, replaced
-- from data/lender_metrics.csv on API start. Public, unlike bank_metrics, which holds the
-- owner's own rows. fiscal_year is "2082/83" and quarter "Q4", so both sort as text.
CREATE TABLE lender_metrics (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies(id),
    fiscal_year TEXT NOT NULL,
    quarter TEXT NOT NULL,
    npl_percent REAL NOT NULL,
    car_percent REAL NOT NULL,
    published_date TEXT NOT NULL,
    source_url TEXT NOT NULL,
    UNIQUE (company_id, fiscal_year, quarter)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE lender_metrics;
-- +goose StatementEnd
