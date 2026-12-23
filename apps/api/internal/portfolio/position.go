package portfolio

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// kindOf is the stored form of a transaction kind: the enum name's last word, lower-cased.
func kindOf(k ntxv1.TransactionKind) string {
	return strings.ToLower(strings.TrimPrefix(k.String(), "TRANSACTION_KIND_"))
}

func kindFrom(s string) ntxv1.TransactionKind {
	return ntxv1.TransactionKind(ntxv1.TransactionKind_value["TRANSACTION_KIND_"+strings.ToUpper(s)])
}

func isSale(tx sqlc.Transaction) bool {
	return tx.Kind == kindOf(ntxv1.TransactionKind_TRANSACTION_KIND_SELL)
}

// validTransaction is the one guard on a transaction row, for the form and the import alike.
func validTransaction(tx sqlc.Transaction) error {
	day, err := time.Parse(time.DateOnly, tx.Day)
	if err != nil {
		return err
	}
	if today := nepalToday(); day.After(today) {
		return fmt.Errorf("%s is after today, %s in Nepal", tx.Day, today.Format(time.DateOnly))
	}
	kind := kindFrom(tx.Kind)
	if kind == ntxv1.TransactionKind_TRANSACTION_KIND_UNSPECIFIED || kindOf(kind) != tx.Kind ||
		tx.Quantity <= 0 || tx.Price < 0 {
		return errors.New("choose a kind, and enter a quantity above zero and a price")
	}
	return nil
}

// replayOrder is the transactions by day. The rows carry no time, so one day keeps the
// order it was entered in, unless that oversells: then the day's credits come first.
func replayOrder(txs []sqlc.Transaction) []sqlc.Transaction {
	out := slices.Clone(txs)
	slices.SortStableFunc(out, func(a, b sqlc.Transaction) int { return cmp.Compare(a.Day, b.Day) })
	var held int64
	for start := 0; start < len(out); {
		low, end := held, start
		for ; end < len(out) && out[end].Day == out[start].Day; end++ {
			if isSale(out[end]) {
				held -= out[end].Quantity
			} else {
				held += out[end].Quantity
			}
			low = min(low, held)
		}
		if low < 0 {
			slices.SortStableFunc(out[start:end], func(a, b sqlc.Transaction) int {
				return int(flag(isSale(a)) - flag(isSale(b)))
			})
		}
		held, start = max(held, 0), end
	}
	return out
}

// oversold names the first sale, in replay order, of more shares than were held that day.
func oversold(txs []sqlc.Transaction) error {
	var held int64
	for _, tx := range replayOrder(txs) {
		if !isSale(tx) {
			held += tx.Quantity
			continue
		}
		if tx.Quantity > held {
			return fmt.Errorf(
				"you held %s on %s, %d fewer than the sale of %d",
				plural(int(held), "share"), tx.Day, tx.Quantity-held, tx.Quantity,
			)
		}
		held -= tx.Quantity
	}
	return nil
}

// position derives quantity and weighted average cost as TMS does: every credit
// (buy, bonus, rights, IPO) adds its cost to the book, so a zero-price bonus lowers
// WAC; a sale removes shares at WAC and leaves it unchanged.
func position(txs []sqlc.Transaction) (qty int64, wac float64) {
	var cost float64
	for _, tx := range replayOrder(txs) {
		if isSale(tx) {
			cost -= float64(tx.Quantity) * wac
			qty -= tx.Quantity
			if qty <= 0 {
				qty, cost, wac = 0, 0, 0
			}
			continue
		}
		cost += float64(tx.Quantity) * tx.Price
		qty += tx.Quantity
		if qty > 0 {
			wac = cost / float64(qty)
		}
	}
	return qty, wac
}
