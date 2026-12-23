-- name: DeleteLenderMetrics :exec
DELETE FROM lender_metrics;

-- name: InsertLenderMetric :exec
INSERT INTO lender_metrics (company_id, fiscal_year, quarter, npl_percent, car_percent, published_date, source_url)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ListLenderMetrics :many
SELECT * FROM lender_metrics ORDER BY company_id, fiscal_year, quarter;

-- Every quarter of every lender in a sector, newest first. A delisted lender's page still
-- shows its own row; status keeps it out of the median.
-- name: ListSectorLenderMetrics :many
SELECT m.*, c.status FROM lender_metrics m
JOIN companies c ON c.id = m.company_id
WHERE c.sector = ?
ORDER BY m.fiscal_year DESC, m.quarter DESC;
