package hydro

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/gen/go/ntx/v1/ntxv1connect"
	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/story"
)

const readingDays = 7

// Service serves the plant list with states computed at read time; nothing about
// a state is stored (GLOSSARY: Plant state).
type Service struct {
	ntxv1connect.UnimplementedHydroServiceHandler
	queries *sqlc.Queries
	now     func() time.Time

	// The percentile pass sorts every plant's ten years of rows, seconds of work
	// that only changes when the weather job writes; it is kept until it does.
	mu        sync.Mutex
	lines     map[int64]highLine
	linesAsOf string
}

// highLine is a plant's ten-year 95th percentile of modelled discharge; missed when
// the model's figures there are not usable (GridMisses).
type highLine struct {
	m3s    float64
	missed bool
}

func NewService(queries *sqlc.Queries) *Service {
	return &Service{queries: queries, now: time.Now}
}

func (s *Service) ListPlants(
	ctx context.Context,
	_ *connect.Request[ntxv1.ListPlantsRequest],
) (*connect.Response[ntxv1.ListPlantsResponse], error) {
	plants, err := s.plants(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	lastRun, err := s.queries.GetLastWeatherRun(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res := &ntxv1.ListPlantsResponse{Plants: plants, Rules: Rules, LastRun: lastRun}
	states := map[string][]ntxv1.PlantState{}
	for _, p := range plants {
		states[p.Basin] = append(states[p.Basin], p.State)
	}
	for _, name := range Basins {
		res.Basins = append(res.Basins, &ntxv1.Basin{
			Name:       name,
			State:      BasinState(states[name]),
			PlantCount: int32(len(states[name])), //nolint:gosec // a few hundred plants
		})
	}
	res.Opening = MapOpening(plants, res.Basins)
	return connect.NewResponse(res), nil
}

func (s *Service) GetCompanyPlants(
	ctx context.Context,
	req *connect.Request[ntxv1.GetCompanyPlantsRequest],
) (*connect.Response[ntxv1.GetCompanyPlantsResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}
	plants, err := s.plants(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res := &ntxv1.GetCompanyPlantsResponse{}
	for _, p := range plants {
		if strings.EqualFold(p.Symbol, req.Msg.Symbol) {
			res.Plants = append(res.Plants, p)
		}
	}
	res.Opening = CompanyOpening(res.Plants)
	return connect.NewResponse(res), nil
}

func (s *Service) GetPlantReadings(
	ctx context.Context,
	req *connect.Request[ntxv1.GetPlantReadingsRequest],
) (*connect.Response[ntxv1.GetPlantReadingsResponse], error) {
	rows, err := s.queries.ListRecentReadings(ctx, sqlc.ListRecentReadingsParams{
		PlantID: req.Msg.PlantId, Limit: readingDays,
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	lines, err := s.percentiles(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res := &ntxv1.GetPlantReadingsResponse{}
	for _, r := range rows {
		line, ok := lines[req.Msg.PlantId]
		res.Readings = append(res.Readings, toReading(r, line, ok))
	}
	return connect.NewResponse(res), nil
}

// plants joins every plant with its latest reading and discharge percentile and
// applies the rules. The whole table is a few hundred rows, so one pass serves
// both the map and a company's section.
func (s *Service) plants(ctx context.Context) ([]*ntxv1.Plant, error) {
	rows, err := s.queries.ListHydroPlants(ctx, story.RatingVersion)
	if err != nil {
		return nil, fmt.Errorf("list plants: %w", err)
	}
	// Every company's quarterly rows, so PE is priced as the screener prices it.
	earningsRows, err := s.queries.ListEarningsRows(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("earnings: %w", err)
	}
	quarterly := story.ByCompany(earningsRows)
	latestRows, err := s.queries.ListLatestReadings(ctx)
	if err != nil {
		return nil, fmt.Errorf("latest readings: %w", err)
	}
	latest := make(map[int64]sqlc.HydroReading, len(latestRows))
	for _, r := range latestRows {
		latest[r.PlantID] = r
	}
	lines, err := s.percentiles(ctx)
	if err != nil {
		return nil, err
	}
	today := s.now().In(nepalTime)
	out := make([]*ntxv1.Plant, 0, len(rows))
	for _, r := range rows {
		p := toPlant(r, quarterly[r.CompanyID.Int64])
		line, hasLine := lines[r.ID]
		switch {
		case line.missed:
			p.DischargeNote, p.Threshold = GridMissNote, GridMissReason(line.m3s, r.Mw)
		case hasLine:
			p.DischargeP95, p.Threshold = &line.m3s, Threshold(line.m3s)
		}
		if l, ok := latest[r.ID]; ok {
			p.Latest = toReading(l, line, hasLine)
			p.State = p.Latest.State
			p.Stale = Stale(l.Day, today)
		}
		out = append(out, p)
	}
	return out, nil
}

// percentiles is each plant's high-discharge line, absent until it has rows. Recomputed only after a weather run; the day the window's floor
// moves without one, the map is a day old, which no rule can notice.
func (s *Service) percentiles(ctx context.Context) (map[int64]highLine, error) {
	lastRun, err := s.queries.GetLastWeatherRun(ctx)
	if err != nil {
		return nil, fmt.Errorf("last weather run: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lines != nil && s.linesAsOf == lastRun {
		return s.lines, nil
	}
	plants, err := s.queries.ListAllHydroPlants(ctx)
	if err != nil {
		return nil, fmt.Errorf("list plants: %w", err)
	}
	mw := make(map[int64]float64, len(plants))
	for _, p := range plants {
		mw[p.ID] = p.Mw
	}
	floor := s.now().In(nepalTime).AddDate(-dischargeYears, 0, 0).Format(time.DateOnly)
	rows, err := s.queries.ListDischargeP95(ctx, floor)
	if err != nil {
		return nil, fmt.Errorf("discharge percentile: %w", err)
	}
	lines := make(map[int64]highLine, len(rows))
	for _, r := range rows {
		v := r.DischargeM3s.Float64
		lines[r.PlantID] = highLine{m3s: v, missed: GridMisses(v, mw[r.PlantID])}
	}
	s.lines, s.linesAsOf = lines, lastRun
	return lines, nil
}

func toPlant(r sqlc.ListHydroPlantsRow, quarterly []sqlc.Fundamental) *ntxv1.Plant {
	p := &ntxv1.Plant{
		Id: r.ID, Symbol: r.Symbol, CompanyName: r.CompanyName.String, Plant: r.Plant, River: r.River,
		Basin: r.Basin, District: r.District, Mw: r.Mw, Lat: r.Lat, Lon: r.Lon, Status: r.Status,
		SourceUrl: r.SourceUrl, Rating: r.Rating.String, CloseDate: r.CloseDate.String,
		RatingReason: r.RatingReason.String, PriceLabel: r.PriceLabel.String,
	}
	earnings, priced := story.LatestEarnings(quarterly)
	if priced {
		p.Period = earnings.Period
	}
	if r.ClosePrice.Valid {
		close := r.ClosePrice.Float64
		p.Close = &close
		if priced && earnings.EPS > 0 {
			pe := close / earnings.EPS
			p.Pe = &pe
		}
	}
	return p
}

func toReading(r sqlc.HydroReading, line highLine, hasLine bool) *ntxv1.Reading {
	if line.missed {
		r.DischargeM3s, r.DischargeSource = sql.NullFloat64{}, sql.NullString{}
	}
	out := &ntxv1.Reading{
		Day: r.Day, RainSource: r.RainSource.String, DischargeSource: r.DischargeSource.String,
		State: PlantState(r, line.m3s, hasLine),
	}
	if r.RainMm.Valid {
		out.RainMm = &r.RainMm.Float64
	}
	if r.DischargeM3s.Valid {
		out.DischargeM3S = &r.DischargeM3s.Float64
	}
	return out
}
