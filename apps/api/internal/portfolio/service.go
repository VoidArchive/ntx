// Package portfolio serves the owner's holdings behind one token (ADR 0006).
package portfolio

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/gen/go/ntx/v1/ntxv1connect"
	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/story"
)

// now is the page's clock; tests pin it.
var now = time.Now

var nepalTime = time.FixedZone("NPT", 5*3600+45*60)

// nepalToday is the calendar day in Nepal as a UTC midnight, the form every stored day
// parses to; the server's own UTC day is still yesterday from 18:15.
func nepalToday() time.Time {
	y, m, d := now().In(nepalTime).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// TokenHeader carries the owner token on every personal call.
const TokenHeader = "Ntx-Owner-Token" //nolint:gosec // a header name, not a credential

type Service struct {
	ntxv1connect.UnimplementedPortfolioServiceHandler
	db      *sql.DB // for the import's one transaction
	queries *sqlc.Queries
}

// Handler mounts the service behind the token; an empty token refuses everyone.
func Handler(db *sql.DB, token string) (string, http.Handler) {
	return ntxv1connect.NewPortfolioServiceHandler(
		&Service{db: db, queries: sqlc.New(db)},
		connect.WithInterceptors(ownerOnly(token)),
	)
}

// ownerOnly answers a missing and a wrong token identically, with no detail.
func ownerOnly(token string) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			got := req.Header().Get(TokenHeader)
			if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				return nil, connect.NewError(connect.CodeUnauthenticated, nil)
			}
			return next(ctx, req)
		}
	}
}

func normSymbol(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func statusOf(s ntxv1.HoldingStatus) string {
	if s == ntxv1.HoldingStatus_HOLDING_STATUS_UNSPECIFIED {
		s = ntxv1.HoldingStatus_HOLDING_STATUS_HOLD
	}
	return strings.ToLower(strings.TrimPrefix(s.String(), "HOLDING_STATUS_"))
}

func statusFrom(s string) ntxv1.HoldingStatus {
	return ntxv1.HoldingStatus(ntxv1.HoldingStatus_value["HOLDING_STATUS_"+strings.ToUpper(s)])
}

func (s *Service) GetPortfolio(
	ctx context.Context,
	req *connect.Request[ntxv1.GetPortfolioRequest],
) (*connect.Response[ntxv1.GetPortfolioResponse], error) {
	res, err := s.portfolio(ctx, req.Msg.GetFundNavs())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

// portfolio is the whole page: holdings with weights, gate verdicts, caps and the lede.
func (s *Service) portfolio(ctx context.Context, navs map[string]float64) (*ntxv1.GetPortfolioResponse, error) {
	holdings, err := s.load(ctx, navs)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res := &ntxv1.GetPortfolioResponse{Holdings: holdings}
	for _, h := range holdings {
		res.TotalValue += h.GetValue()
		if h.GetQuantity() == 0 {
			continue
		}
		if h.GetIsFund() {
			res.Funds++
			continue
		}
		res.Positions++
	}
	for _, h := range holdings {
		if res.TotalValue > 0 {
			h.WeightPercent = 100 * h.GetValue() / res.TotalValue
		}
	}
	profitTotal(res)
	rules, err := s.queries.GetRules(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res.Rules = rulesToProto(rules)
	bank, err := s.bankQuarters(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if err := s.judge(ctx, holdings, bank); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	plants, err := s.queries.ListAllHydroPlants(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res.Caps = caps(res, rules, plants)
	index, err := s.indexYear(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	today := nepalToday()
	res.OrderSheet = sheet(month(today), rules, index, holdings)
	res.Calendar = calendar(today, holdings)
	res.CalendarOpening = calendarOpening(res.Calendar)
	if res.Candidates, err = s.candidates(ctx, res, rules, plants, bank, today); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res.CandidatesOpening = candidatesOpening(res.Candidates, res, rules)
	closes, err := s.monthCloses(ctx, holdings)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	res.Goal = goal(today, rules, res, closes)
	res.Opening = opening(res)
	return res, nil
}

// monthCloses is each held company's month-end closes since the book's first
// transaction, by symbol, for the goal chart.
func (s *Service) monthCloses(
	ctx context.Context,
	holdings []*ntxv1.Holding,
) (map[string][]sqlc.ListMonthEndClosesRow, error) {
	out := map[string][]sqlc.ListMonthEndClosesRow{}
	flows := cashFlows(holdings)
	if len(flows) == 0 {
		return out, nil
	}
	since := flows[0].day.Format(time.DateOnly)
	for _, h := range holdings {
		if h.GetIsFund() || len(h.GetTransactions()) == 0 {
			continue
		}
		c, err := s.queries.GetCompany(ctx, h.GetSymbol())
		if err != nil {
			return nil, fmt.Errorf("company %s: %w", h.GetSymbol(), err)
		}
		rows, err := s.queries.ListMonthEndCloses(
			ctx,
			sqlc.ListMonthEndClosesParams{CompanyID: c.ID, BusinessDate: since},
		)
		if err != nil {
			return nil, err
		}
		out[h.GetSymbol()] = rows
	}
	return out, nil
}

// candidates prices the screener as the screener page does and filters it by the rules.
// shortcut: every company's quarterly rows are parsed per request, as ListScreener does; store the trailing PE beside the rating when the page feels slow.
func (s *Service) candidates(
	ctx context.Context,
	res *ntxv1.GetPortfolioResponse,
	rules sqlc.Rule,
	plants []sqlc.HydroPlant,
	bank map[int64][]bankQuarter,
	today time.Time,
) ([]*ntxv1.Candidate, error) {
	rows, err := s.queries.ListScreener(ctx, story.RatingVersion)
	if err != nil {
		return nil, err
	}
	earningsRows, err := s.queries.ListEarningsRows(ctx, nil)
	if err != nil {
		return nil, err
	}
	quarterly := story.ByCompany(earningsRows)
	pes := map[int64]priced{}
	for _, row := range rows {
		if e, ok := story.LatestEarnings(quarterly[row.ID]); ok && e.EPS > 0 && row.ClosePrice.Valid {
			pes[row.ID] = priced{row.ClosePrice.Float64 / e.EPS, e.Period}
		}
	}
	return candidates(rows, pes, res, rules, plants, bank, today), nil
}

// indexYear is the index's trailing 52 weeks of closes, oldest first; nil without a market day.
func (s *Service) indexYear(ctx context.Context) ([]sqlc.ListIndexClosesRow, error) {
	latest, err := s.queries.GetLatestMarketDay(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	day, err := time.Parse(time.DateOnly, latest.BusinessDate)
	if err != nil {
		return nil, err
	}
	return s.queries.ListIndexCloses(ctx, day.AddDate(0, 0, -364).Format(time.DateOnly))
}

// opening is the lede: the value at its close, then what the owner's rules say. The order
// sheet's own sentence heads its section.
func opening(p *ntxv1.GetPortfolioResponse) string {
	if len(p.GetHoldings()) == 0 {
		return "You have not recorded any holdings yet."
	}
	parts := []string{value(p)}
	var triggered []string
	needs := 0
	for _, h := range p.GetHoldings() {
		for _, g := range h.GetGates() {
			switch g.GetVerdict() {
			case Triggered:
				triggered = append(triggered, h.GetSymbol()+" "+g.GetLabel())
			case NeedsData:
				needs++
			}
		}
	}
	if len(triggered) > 0 {
		parts = append(
			parts,
			fmt.Sprintf("%s triggered: %s.", plural(len(triggered), "gate"), strings.Join(triggered, ", ")),
		)
	}
	if needs == 1 {
		parts = append(parts, "1 gate needs data.")
	} else if needs > 1 {
		parts = append(parts, fmt.Sprintf("%d gates need data.", needs))
	}
	var over []string
	for _, c := range p.GetCaps() {
		if c.GetVerdict() != Holds {
			over = append(over, c.GetDetail())
		}
	}
	if len(over) > 0 {
		parts = append(parts, "Over cap: "+strings.Join(over, ", ")+".")
	}
	return strings.Join(parts, " ")
}

// value names the newest close the total rests on; fund rows carry their own NAV date.
func value(p *ntxv1.GetPortfolioResponse) string {
	across := plural(int(p.GetPositions()), "position")
	if p.GetFunds() > 0 {
		across += " and " + plural(int(p.GetFunds()), "fund")
	}
	day := ""
	for _, h := range p.GetHoldings() {
		day = max(day, h.GetCloseDay())
	}
	if day == "" {
		return fmt.Sprintf("Rs %s across %s, at the latest NAV.", rupees(p.GetTotalValue()), across)
	}
	return fmt.Sprintf("Rs %s across %s, at the %s close.", rupees(p.GetTotalValue()), across, day)
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// rupees prints lakh above one lakh and a grouped integer below, as the owner's note does.
func rupees(rs float64) string {
	if rs >= 1e5 {
		return fmt.Sprintf("%.2f lakh", rs/1e5)
	}
	whole := fmt.Sprintf("%.0f", rs)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return whole
}

// load builds every holding with its derived position, price and rows. Funds are
// priced from the NAVs the caller sends; weights are the caller's to fill once the total is known.
func (s *Service) load(ctx context.Context, navs map[string]float64) ([]*ntxv1.Holding, error) {
	rows, err := s.queries.ListHoldings(ctx)
	if err != nil {
		return nil, err
	}
	txs, err := s.queries.ListTransactions(ctx)
	if err != nil {
		return nil, err
	}
	notes, err := s.queries.ListNotes(ctx)
	if err != nil {
		return nil, err
	}
	byHolding := map[int64][]sqlc.Transaction{}
	for _, tx := range txs {
		byHolding[tx.HoldingID] = append(byHolding[tx.HoldingID], tx)
	}
	notesBy := map[int64][]sqlc.HoldingNote{}
	for _, n := range notes {
		notesBy[n.HoldingID] = append(notesBy[n.HoldingID], n)
	}
	gates, err := s.queries.ListGates(ctx)
	if err != nil {
		return nil, err
	}
	gatesBy := map[int64][]sqlc.Gate{}
	for _, g := range gates {
		gatesBy[g.HoldingID] = append(gatesBy[g.HoldingID], g)
	}

	out := make([]*ntxv1.Holding, 0, len(rows))
	for _, r := range rows {
		qty, wac := position(byHolding[r.ID])
		h := &ntxv1.Holding{
			Symbol:            r.Symbol,
			Name:              r.CompanyName.String,
			Sector:            r.Sector.String,
			Status:            statusFrom(r.Status),
			TargetShares:      r.TargetShares,
			AllocationPercent: r.AllocationPercent,
			CarryRs:           r.CarryRs,
			DrawdownGate:      r.DrawdownGate != 0,
			Thesis:            r.Thesis,
			FrozenReason:      r.FrozenReason,
			ReviewDate:        r.ReviewDate,
			Quantity:          qty,
			Wac:               wac,
			IsFund:            !r.CompanyID.Valid,
		}
		if h.IsFund {
			h.Name, h.Sector = r.Symbol, "Mutual Fund"
			if nav, ok := navs[r.Symbol]; ok {
				h.Close = &nav
			}
		} else if r.ClosePrice.Valid {
			h.Close, h.CloseDay = &r.ClosePrice.Float64, r.CloseDay
		}
		if h.Close != nil {
			h.Value = float64(qty) * *h.Close
		}
		profit(h)
		for _, tx := range byHolding[r.ID] {
			h.Transactions = append(h.Transactions, &ntxv1.Transaction{
				Id: tx.ID, Day: tx.Day, Kind: kindFrom(tx.Kind), Quantity: tx.Quantity, Price: tx.Price,
			})
		}
		for _, n := range notesBy[r.ID] {
			h.Notes = append(h.Notes, &ntxv1.Note{Id: n.ID, Day: n.Day, Text: n.Text})
		}
		h.Gates = gatesToProto(r.Symbol, gatesBy[r.ID])
		out = append(out, h)
	}
	return out, nil
}

func (s *Service) UpsertHolding(
	ctx context.Context,
	req *connect.Request[ntxv1.UpsertHoldingRequest],
) (*connect.Response[ntxv1.UpsertHoldingResponse], error) {
	m := req.Msg
	symbol := normSymbol(m.GetSymbol())
	if symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}
	if m.GetReviewDate() != "" {
		if _, err := time.Parse(time.DateOnly, m.GetReviewDate()); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
	}
	gate, err := s.drawdownDefault(ctx, symbol, m.DrawdownGate)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	row := sqlc.UpsertHoldingParams{
		Symbol:            symbol,
		Status:            statusOf(m.GetStatus()),
		TargetShares:      m.GetTargetShares(),
		AllocationPercent: m.GetAllocationPercent(),
		CarryRs:           m.GetCarryRs(),
		DrawdownGate:      gate,
		Thesis:            m.GetThesis(),
		FrozenReason:      m.GetFrozenReason(),
		ReviewDate:        m.GetReviewDate(),
	}
	if m.GetCreate() {
		_, err = s.queries.InsertHolding(ctx, sqlc.InsertHoldingParams(row))
	} else {
		_, err = s.queries.UpsertHolding(ctx, row)
	}
	if errors.Is(err, sql.ErrNoRows) {
		held := errors.New("You already have " + symbol + ". Open it to edit.")
		return nil, connect.NewError(connect.CodeAlreadyExists, held)
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	p, err := s.portfolio(ctx, nil)
	if err != nil {
		return nil, err
	}
	for _, h := range p.GetHoldings() {
		if h.GetSymbol() == symbol {
			return connect.NewResponse(&ntxv1.UpsertHoldingResponse{Holding: h}), nil
		}
	}
	return nil, connect.NewError(connect.CodeInternal, errors.New("holding vanished after upsert"))
}

// drawdownDefault keeps an explicit choice, else an existing row's, else the
// sector's: on for hydropower, whose plants carry the flood and GLOF risk.
func (s *Service) drawdownDefault(ctx context.Context, symbol string, chosen *bool) (int64, error) {
	if chosen != nil {
		return flag(*chosen), nil
	}
	if h, err := s.queries.GetHolding(ctx, symbol); err == nil {
		return h.DrawdownGate, nil
	}
	c, err := s.queries.GetCompany(ctx, symbol)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return flag(isHydro(c.Sector)), nil
}

func (s *Service) DeleteHolding(
	ctx context.Context,
	req *connect.Request[ntxv1.DeleteHoldingRequest],
) (*connect.Response[ntxv1.DeleteHoldingResponse], error) {
	if err := s.queries.DeleteHolding(ctx, normSymbol(req.Msg.GetSymbol())); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&ntxv1.DeleteHoldingResponse{}), nil
}

func (s *Service) holding(ctx context.Context, symbol string) (sqlc.Holding, error) {
	h, err := s.queries.GetHolding(ctx, normSymbol(symbol))
	if errors.Is(err, sql.ErrNoRows) {
		return h, connect.NewError(connect.CodeNotFound, fmt.Errorf("no holding %q", symbol))
	}
	if err != nil {
		return h, connect.NewError(connect.CodeInternal, err)
	}
	return h, nil
}

func (s *Service) AddTransaction(
	ctx context.Context,
	req *connect.Request[ntxv1.AddTransactionRequest],
) (*connect.Response[ntxv1.AddTransactionResponse], error) {
	m := req.Msg
	added := sqlc.Transaction{
		Day: m.GetDay(), Kind: kindOf(m.GetKind()), Quantity: m.GetQuantity(), Price: m.GetPrice(),
	}
	if err := validTransaction(added); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	h, err := s.holding(ctx, m.GetSymbol())
	if err != nil {
		return nil, err
	}
	// Only a sale can take the count below zero; a credit is always let in, so a book
	// already short can be repaired by entering the purchase it lacks.
	if isSale(added) {
		txs, err := s.queries.ListTransactionsByHolding(ctx, h.ID)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		if err := oversold(append(txs, added)); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
	}
	tx, err := s.queries.InsertTransaction(ctx, sqlc.InsertTransactionParams{
		HoldingID: h.ID, Day: added.Day, Kind: added.Kind, Quantity: added.Quantity, Price: added.Price,
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&ntxv1.AddTransactionResponse{Transaction: &ntxv1.Transaction{
		Id: tx.ID, Day: tx.Day, Kind: kindFrom(tx.Kind), Quantity: tx.Quantity, Price: tx.Price,
	}}), nil
}

// DeleteTransaction refuses to take away shares a later sale needs. Removing a sale is always
// let in: it can only raise the count.
func (s *Service) DeleteTransaction(
	ctx context.Context,
	req *connect.Request[ntxv1.DeleteTransactionRequest],
) (*connect.Response[ntxv1.DeleteTransactionResponse], error) {
	id := req.Msg.GetId()
	tx, err := s.queries.GetTransaction(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("this transaction is already removed"))
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if !isSale(tx) {
		txs, err := s.queries.ListTransactionsByHolding(ctx, tx.HoldingID)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		rest := slices.DeleteFunc(txs, func(t sqlc.Transaction) bool { return t.ID == id })
		if err := oversold(rest); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("without it %w", err))
		}
	}
	if err := s.queries.DeleteTransaction(ctx, id); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&ntxv1.DeleteTransactionResponse{}), nil
}

func (s *Service) AddNote(
	ctx context.Context,
	req *connect.Request[ntxv1.AddNoteRequest],
) (*connect.Response[ntxv1.AddNoteResponse], error) {
	m := req.Msg
	if _, err := time.Parse(time.DateOnly, m.GetDay()); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	if strings.TrimSpace(m.GetText()) == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("write something in the note"))
	}
	h, err := s.holding(ctx, m.GetSymbol())
	if err != nil {
		return nil, err
	}
	n, err := s.queries.InsertNote(
		ctx,
		sqlc.InsertNoteParams{HoldingID: h.ID, Day: m.GetDay(), Text: strings.TrimSpace(m.GetText())},
	)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&ntxv1.AddNoteResponse{Note: &ntxv1.Note{Id: n.ID, Day: n.Day, Text: n.Text}}), nil
}

// gatesToProto carries the stored rule; judge fills the verdict.
func gatesToProto(symbol string, gates []sqlc.Gate) []*ntxv1.Gate {
	out := make([]*ntxv1.Gate, 0, len(gates))
	for _, g := range gates {
		pg := &ntxv1.Gate{
			Id:        g.ID,
			Symbol:    symbol,
			Kind:      gateKindFrom(g.Kind),
			Metric:    g.Metric,
			Direction: directionFrom(g.Direction),
			Threshold: g.Threshold,
			Periods:   int32(min(g.Periods, 1<<31-1)), //nolint:gosec // clamped
			Text:      g.Text,
			CheckedOn: g.CheckedOn,
			Label:     g.Text,
		}
		if pg.Kind == ntxv1.GateKind_GATE_KIND_METRIC {
			pg.Label, pg.Unit = label(g.Metric, g.Direction, g.Threshold, int(g.Periods)), metrics[g.Metric].unit
		}
		out = append(out, pg)
	}
	return out
}

func (s *Service) MarkMonthExecuted(
	ctx context.Context,
	req *connect.Request[ntxv1.MarkMonthExecutedRequest],
) (*connect.Response[ntxv1.MarkMonthExecutedResponse], error) {
	for symbol, carry := range req.Msg.GetCarries() {
		if carry < 0 {
			return nil, connect.NewError(
				connect.CodeInvalidArgument,
				fmt.Errorf("%s: a carry cannot be negative", symbol),
			)
		}
		if _, err := s.holding(ctx, symbol); err != nil {
			return nil, err
		}
		if err := s.queries.UpdateHoldingCarry(
			ctx,
			sqlc.UpdateHoldingCarryParams{CarryRs: carry, Symbol: normSymbol(symbol)},
		); err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
	}
	return connect.NewResponse(&ntxv1.MarkMonthExecutedResponse{}), nil
}
