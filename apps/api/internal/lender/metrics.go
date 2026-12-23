// Package lender loads the NPL and capital ratio Nepal Rastra Bank publishes for
// each lender (GLOSSARY: NPL, Capital ratio).
package lender

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

var columns = []string{
	"symbol", "fiscal_year", "quarter", "npl_percent", "car_percent", "published_date", "source_url",
}

// Metric is one CSV row; the insert's CompanyID is filled from Symbol when it is stored.
type Metric struct {
	Symbol string
	sqlc.InsertLenderMetricParams
}

// ReadMetrics parses data/lender_metrics.csv. One bad row fails the whole load: a
// wrong figure must not reach a page (ADR 0002).
func ReadMetrics(r io.Reader) ([]Metric, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || !slices.Equal(rows[0], columns) {
		return nil, fmt.Errorf("header must be %s", strings.Join(columns, ","))
	}
	if len(rows) == 1 {
		return nil, errors.New("no rows")
	}
	metrics := make([]Metric, 0, len(rows)-1)
	seen := map[string]bool{}
	for i, rec := range rows[1:] {
		m, err := parseMetric(rec)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i+2, err)
		}
		key := strings.Join(rec[:3], " ")
		if seen[key] {
			return nil, fmt.Errorf("row %d: %s appears twice", i+2, key)
		}
		seen[key] = true
		metrics = append(metrics, m)
	}
	return metrics, nil
}

func parseMetric(rec []string) (Metric, error) {
	m := Metric{Symbol: rec[0]}
	m.FiscalYear, m.Quarter, m.PublishedDate, m.SourceUrl = rec[1], rec[2], rec[5], rec[6]
	if m.Symbol == "" {
		return m, errors.New("symbol is required")
	}
	// The stored text is compared and sorted, so only the canonical spelling is accepted.
	y, err := fiscal.ParseYear(m.FiscalYear)
	if err != nil || y.String() != m.FiscalYear {
		return m, fmt.Errorf("fiscal_year %q must look like 2082/83", m.FiscalYear)
	}
	q, err := fiscal.ParseQuarter(m.Quarter)
	if err != nil || q == fiscal.Annual || q.String() != m.Quarter {
		return m, fmt.Errorf("quarter %q must be Q1 to Q4", m.Quarter)
	}
	if m.NplPercent, err = parsePercent(rec[3], 0, 100); err != nil {
		return m, fmt.Errorf("npl_percent %w", err)
	}
	// A lender whose losses exceed its capital has a negative ratio.
	if m.CarPercent, err = parsePercent(rec[4], -200, 100); err != nil {
		return m, fmt.Errorf("car_percent %w", err)
	}
	end, err := fiscal.QuarterEnd(y, q)
	if err != nil {
		return m, err
	}
	published, err := time.Parse(time.DateOnly, m.PublishedDate)
	if err != nil || !published.After(end) {
		return m, fmt.Errorf("published_date %q must be a day after %s %s ended", m.PublishedDate, q, y)
	}
	if !strings.HasPrefix(m.SourceUrl, "http") {
		return m, errors.New("source_url is required (ADR 0002)")
	}
	return m, nil
}

func parsePercent(raw string, low, high float64) (float64, error) {
	v, err := strconv.ParseFloat(raw, 64)
	// Written so that NaN, which ParseFloat accepts, fails too.
	if err != nil || !(v >= low && v <= high) {
		return 0, fmt.Errorf("%q must be %v to %v", raw, low, high)
	}
	return v, nil
}

// SyncMetrics replaces the table with the CSV at path, which holds every quarter, so a
// corrected or removed row never lingers. A missing file is logged and leaves the table alone.
func SyncMetrics(ctx context.Context, db *sql.DB, path string) error {
	f, err := os.Open(path) //nolint:gosec // the path is configuration, not user input
	if errors.Is(err, fs.ErrNotExist) {
		slog.Warn("lender metrics csv missing; keeping the stored rows", "path", path)
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	metrics, err := ReadMetrics(f)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	unknown, err := replaceAll(ctx, sqlc.New(tx), metrics)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if len(unknown) > 0 {
		slog.Warn("lender metric symbols match no company", "symbols", unknown)
	}
	slog.Info("lender metrics synced", "rows", len(metrics)-len(unknown))
	return nil
}

// replaceAll returns the symbol of each row it could not store for want of a company.
func replaceAll(ctx context.Context, q *sqlc.Queries, metrics []Metric) ([]string, error) {
	if err := q.DeleteLenderMetrics(ctx); err != nil {
		return nil, err
	}
	var unknown []string
	for _, m := range metrics {
		c, err := q.GetCompany(ctx, m.Symbol)
		if errors.Is(err, sql.ErrNoRows) {
			unknown = append(unknown, m.Symbol)
			continue
		}
		if err != nil {
			return nil, err
		}
		m.CompanyID = c.ID
		if err := q.InsertLenderMetric(ctx, m.InsertLenderMetricParams); err != nil {
			return nil, fmt.Errorf("insert %s %s %s: %w", m.Symbol, m.Quarter, m.FiscalYear, err)
		}
	}
	return unknown, nil
}
