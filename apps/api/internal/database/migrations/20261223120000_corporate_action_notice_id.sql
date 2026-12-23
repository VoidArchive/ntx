-- +goose Up
-- The old key (company_id, fiscal_year, submitted_date) never matched, because
-- submitted_date was always NULL and NULLs are distinct in UNIQUE: every sync
-- inserted every notice again. The exchange's notice id is the key instead.
-- SQLite cannot drop a table constraint, so the table is rebuilt.
CREATE TABLE corporate_actions_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id BIGINT NOT NULL REFERENCES companies(id),
    fiscal_year TEXT NOT NULL,
    bonus_percentage REAL DEFAULT 0,
    right_percentage REAL,
    cash_dividend REAL,
    submitted_date TEXT,
    notice_headline TEXT,
    notice_body TEXT,
    notice_url TEXT,
    notice_id BIGINT, -- NULL on rows stored before this migration, until the company's next dividend sync
    UNIQUE(company_id, notice_id)
);

INSERT INTO corporate_actions_new (id, company_id, fiscal_year, bonus_percentage, right_percentage, cash_dividend, submitted_date, notice_headline, notice_body, notice_url)
SELECT MIN(id), company_id, fiscal_year, bonus_percentage, right_percentage, cash_dividend, submitted_date, notice_headline, notice_body, notice_url
FROM corporate_actions
GROUP BY company_id, fiscal_year, bonus_percentage, right_percentage, cash_dividend, submitted_date, notice_headline, notice_body, notice_url;

DROP TABLE corporate_actions;
ALTER TABLE corporate_actions_new RENAME TO corporate_actions;
CREATE INDEX idx_corporate_actions_company ON corporate_actions(company_id);

-- +goose Down
CREATE TABLE corporate_actions_old (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id BIGINT NOT NULL REFERENCES companies(id),
    fiscal_year TEXT NOT NULL,
    bonus_percentage REAL DEFAULT 0,
    right_percentage REAL,
    cash_dividend REAL,
    submitted_date TEXT,
    notice_headline TEXT,
    notice_body TEXT,
    notice_url TEXT,
    UNIQUE(company_id, fiscal_year, submitted_date)
);

-- submitted_date goes back to NULL: two notices of one year can share a date, which the old key rejects.
INSERT INTO corporate_actions_old (id, company_id, fiscal_year, bonus_percentage, right_percentage, cash_dividend, notice_headline, notice_body, notice_url)
SELECT id, company_id, fiscal_year, bonus_percentage, right_percentage, cash_dividend, notice_headline, notice_body, notice_url
FROM corporate_actions;

DROP TABLE corporate_actions;
ALTER TABLE corporate_actions_old RENAME TO corporate_actions;
CREATE INDEX idx_corporate_actions_company ON corporate_actions(company_id);
