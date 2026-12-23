-- name: UpsertCompanyRating :exec
INSERT INTO company_ratings (company_id, letter, holds, evaluated, total, version, dividend_record, computed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(company_id) DO UPDATE SET
  letter = excluded.letter,
  holds = excluded.holds,
  evaluated = excluded.evaluated,
  total = excluded.total,
  version = excluded.version,
  dividend_record = excluded.dividend_record,
  computed_at = excluded.computed_at;

-- One row per listed company with the inputs of the screener columns; ratios
-- are divided in Go so a zero never reaches SQL. Every join is LEFT so a
-- company without a filing, a close or a rating still lists.
-- shortcut: the "latest quarterly row" subquery repeats story.sql and sector.sql; fold all three into one view when the quarter ordering next changes.
-- name: ListScreener :many
SELECT c.id, c.symbol, c.name, c.sector,
  o.listed_shares,
  p.close_price, p.turnover,
  prev.close_price AS prev_close,
  f.eps, f.book_value,
  ca.cash_dividend, ca.bonus_percentage, ca.right_percentage,
  r.letter AS rating, r.holds, r.evaluated, r.total, r.dividend_record,
  f.fiscal_year, f.quarter, f.fiscal_year_np, p.business_date,
  lm.npl_percent, lm.car_percent, lm.fiscal_year AS lender_fiscal_year, lm.quarter AS lender_quarter
FROM companies c
LEFT JOIN ownership o ON o.company_id = c.id
LEFT JOIN prices p ON p.id = (
  SELECT p2.id FROM prices p2
  WHERE p2.company_id = c.id AND p2.close_price IS NOT NULL
  ORDER BY p2.business_date DESC LIMIT 1
)
LEFT JOIN prices prev ON prev.id = (
  SELECT p2.id FROM prices p2
  WHERE p2.company_id = c.id AND p2.business_date < p.business_date AND p2.close_price IS NOT NULL
  ORDER BY p2.business_date DESC LIMIT 1
)
LEFT JOIN fundamentals f ON f.id = (
  SELECT f2.id FROM fundamentals f2
  WHERE f2.company_id = c.id AND f2.quarter != ''
  ORDER BY f2.fiscal_year DESC,
    CASE f2.quarter WHEN 'Fourth Quarter' THEN 4 WHEN 'Third Quarter' THEN 3 WHEN 'Second Quarter' THEN 2 ELSE 1 END DESC
  LIMIT 1
)
LEFT JOIN corporate_actions ca ON ca.id = (
  SELECT ca2.id FROM corporate_actions ca2
  WHERE ca2.company_id = c.id
  ORDER BY ca2.fiscal_year DESC, ca2.notice_id DESC, ca2.id
  LIMIT 1
)
LEFT JOIN company_ratings r ON r.company_id = c.id AND r.version = sqlc.arg('version')
LEFT JOIN lender_metrics lm ON lm.id = (
  SELECT lm2.id FROM lender_metrics lm2
  WHERE lm2.company_id = c.id
  ORDER BY lm2.fiscal_year DESC, lm2.quarter DESC LIMIT 1
)
WHERE c.status = 'A'
ORDER BY c.symbol;

-- Listed companies without a rating from the current rule set: every one after a
-- deploy that changed the rules, the remainder after a sync that stopped part-way.
-- name: CountUnratedCompanies :one
SELECT COUNT(*) FROM companies c
WHERE c.status = 'A'
  AND NOT EXISTS (SELECT 1 FROM company_ratings r WHERE r.company_id = c.id AND r.version = ?);
