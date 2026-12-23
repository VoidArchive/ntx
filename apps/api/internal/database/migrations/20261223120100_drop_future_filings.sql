-- +goose Up
-- Filings published before their labelled period ended carry the wrong fiscal
-- year and hide newer rows. The cutoffs sit about two weeks before the real
-- quarter ends (mid October, January, April, July). The fundamentals sync stores
-- each one again under the right year.
DELETE FROM fundamentals
WHERE published_at IS NOT NULL
  AND fiscal_year GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9][0-9][0-9]'
  AND substr(published_at, 1, 10) < CASE quarter
    WHEN 'First Quarter' THEN substr(fiscal_year, 1, 4) || '-10-01'
    WHEN 'Second Quarter' THEN substr(fiscal_year, 6, 4) || '-01-01'
    WHEN 'Third Quarter' THEN substr(fiscal_year, 6, 4) || '-04-01'
    WHEN 'Fourth Quarter' THEN substr(fiscal_year, 6, 4) || '-07-01'
    WHEN '' THEN substr(fiscal_year, 6, 4) || '-07-01'
  END;

-- +goose Down
-- The deleted rows were wrong and stay deleted; a fundamentals sync refills from the exchange.
SELECT 1;
