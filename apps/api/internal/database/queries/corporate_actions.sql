-- A failed corporate-actions call leaves the date and path empty; it must not erase the stored ones.
-- name: UpsertCorporateAction :exec
INSERT INTO corporate_actions (company_id, notice_id, fiscal_year, bonus_percentage, right_percentage, cash_dividend, submitted_date, notice_headline, notice_body, notice_url)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(company_id, notice_id) DO UPDATE SET
  fiscal_year = excluded.fiscal_year,
  bonus_percentage = excluded.bonus_percentage,
  right_percentage = excluded.right_percentage,
  cash_dividend = excluded.cash_dividend,
  submitted_date = COALESCE(excluded.submitted_date, corporate_actions.submitted_date),
  notice_headline = excluded.notice_headline,
  notice_body = excluded.notice_body,
  notice_url = COALESCE(excluded.notice_url, corporate_actions.notice_url);

-- Rows stored before notice ids existed; the sync replaces them with the fetched ones.
-- name: DeleteCorporateActionsWithoutNoticeID :exec
DELETE FROM corporate_actions WHERE company_id = ? AND notice_id IS NULL;

-- Newest first: notice ids grow with time, and rows without one were stored in the feed's newest-first order.
-- name: ListCorporateActionsByCompany :many
SELECT * FROM corporate_actions
WHERE company_id = ?
ORDER BY fiscal_year DESC, notice_id DESC, id;

-- name: GetCorporateActionsBySymbol :many
SELECT ca.* FROM corporate_actions ca
JOIN companies c ON c.id = ca.company_id
WHERE c.symbol = ? COLLATE NOCASE
ORDER BY ca.fiscal_year DESC, ca.notice_id DESC, ca.id;

-- name: GetLatestCorporateAction :one
SELECT ca.* FROM corporate_actions ca
JOIN companies c ON c.id = ca.company_id
WHERE c.symbol = ? COLLATE NOCASE
ORDER BY ca.fiscal_year DESC, ca.notice_id DESC, ca.id
LIMIT 1;
