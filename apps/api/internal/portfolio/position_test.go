package portfolio

import (
	"math"
	"testing"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// MEN in the owner's note: 120 shares at WAC 556.54, then the 20% bonus credits
// 24 shares at no cost, so WAC falls to 66,785 / 144. A later sale leaves WAC alone.
func TestPositionBonusLowersWACAndSellKeepsIt(t *testing.T) {
	txs := []sqlc.Transaction{
		{Kind: kindOf(ntxv1.TransactionKind_TRANSACTION_KIND_BUY), Quantity: 120, Price: 556.54},
		{Kind: kindOf(ntxv1.TransactionKind_TRANSACTION_KIND_BONUS), Quantity: 24, Price: 0},
	}
	qty, wac := position(txs)
	if qty != 144 || math.Abs(wac-463.78) > 0.01 {
		t.Fatalf("after bonus: qty %d wac %.2f, want 144 and 463.78", qty, wac)
	}

	txs = append(
		txs,
		sqlc.Transaction{Kind: kindOf(ntxv1.TransactionKind_TRANSACTION_KIND_SELL), Quantity: 44, Price: 700},
	)
	qty, wac = position(txs)
	if qty != 100 || math.Abs(wac-463.78) > 0.01 {
		t.Fatalf("after sale: qty %d wac %.2f, want 100 and 463.78", qty, wac)
	}
}

// Selling out and buying back starts a fresh book: the old cost does not leak into the new WAC.
func TestPositionSoldOutThenRebought(t *testing.T) {
	txs := []sqlc.Transaction{
		{Kind: kindOf(ntxv1.TransactionKind_TRANSACTION_KIND_BUY), Quantity: 10, Price: 100},
		{Kind: kindOf(ntxv1.TransactionKind_TRANSACTION_KIND_SELL), Quantity: 10, Price: 150},
		{Kind: kindOf(ntxv1.TransactionKind_TRANSACTION_KIND_BUY), Quantity: 10, Price: 200},
	}
	if qty, wac := position(txs); qty != 10 || wac != 200 {
		t.Fatalf("got %d at %.2f, want 10 at 200", qty, wac)
	}
}

func TestPositionWithoutTransactionsIsWatched(t *testing.T) {
	if qty, wac := position(nil); qty != 0 || wac != 0 {
		t.Fatalf("got %d %.2f, want 0 0", qty, wac)
	}
}

func tx(kind, day string, quantity int64, price float64) sqlc.Transaction {
	return sqlc.Transaction{Kind: kind, Day: day, Quantity: quantity, Price: price}
}

func TestOversoldReplaysInDateOrder(t *testing.T) {
	for name, tc := range map[string]struct {
		txs  []sqlc.Transaction
		want string
	}{
		"sale after the purchase": {[]sqlc.Transaction{
			tx("sell", "2026-11-10", 50, 700), tx("buy", "2026-10-10", 100, 600),
		}, ""},
		"sale dated before the purchase": {[]sqlc.Transaction{
			tx("buy", "2026-11-10", 100, 600), tx("sell", "2026-10-10", 50, 700),
		}, "you held 0 shares on 2026-10-10, 50 fewer than the sale of 50"},
		"earlier sale strands a later one": {[]sqlc.Transaction{
			tx("buy", "2026-10-01", 100, 600), tx("sell", "2026-11-05", 100, 700), tx("sell", "2026-10-10", 30, 700),
		}, "you held 70 shares on 2026-11-05, 30 fewer than the sale of 100"},
		"same day, sale entered first": {[]sqlc.Transaction{
			tx("sell", "2026-10-10", 100, 700), tx("buy", "2026-10-10", 100, 600),
		}, ""},
		"bonus and rights count from their day": {[]sqlc.Transaction{
			tx("buy", "2026-10-01", 100, 600), tx("bonus", "2026-10-10", 20, 0), tx("rights", "2026-10-11", 10, 100),
			tx("sell", "2026-10-11", 130, 700),
		}, ""},
		"bonus credited after the sale": {[]sqlc.Transaction{
			tx("buy", "2026-10-01", 100, 600), tx("bonus", "2026-10-12", 20, 0), tx("sell", "2026-10-11", 120, 700),
		}, "you held 100 shares on 2026-10-11, 20 fewer than the sale of 120"},
	} {
		got := ""
		if err := oversold(tc.txs); err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

// A day's rows keep their entered order where it holds, so a sell-out then a buy back
// opens a fresh cost; where it oversells, the day's credits come first.
func TestPositionSettlesOneDayAsOversoldDoes(t *testing.T) {
	first := tx("buy", "2026-10-01", 10, 100)
	for name, tc := range map[string]struct {
		txs []sqlc.Transaction
		qty int64
		wac float64
	}{
		"sold out, bought back": {[]sqlc.Transaction{
			first, tx("sell", "2026-10-10", 10, 150), tx("buy", "2026-10-10", 10, 200),
		}, 10, 200},
		"sale needs the day's purchase": {[]sqlc.Transaction{
			first, tx("sell", "2026-10-10", 15, 150), tx("buy", "2026-10-10", 10, 200),
		}, 5, 150},
	} {
		if err := oversold(tc.txs); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if qty, wac := position(tc.txs); qty != tc.qty || wac != tc.wac {
			t.Errorf("%s: got %d at %.2f, want %d at %.2f", name, qty, wac, tc.qty, tc.wac)
		}
	}
}
