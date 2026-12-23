package price

import (
	"context"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func TestGetPriceHistoryCountsCalendarDays(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)
	if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
		ID: 1, Name: "Chilime", Symbol: "CHCL", Status: "A", Sector: "Hydro Power", InstrumentType: "Equity",
	}); err != nil {
		t.Fatal(err)
	}
	day := func(ago int) string { return time.Now().In(nepalTime).AddDate(0, 0, -ago).Format(time.DateOnly) }
	for _, ago := range []int{0, 7, 8, 365, 366} {
		if err := q.UpsertPrice(ctx, sqlc.UpsertPriceParams{CompanyID: 1, BusinessDate: day(ago)}); err != nil {
			t.Fatal(err)
		}
	}
	week := int32(7)
	for _, c := range []struct {
		days *int32
		want []string
	}{
		{&week, []string{day(0), day(7)}},
		{nil, []string{day(0), day(7), day(8), day(365)}},
	} {
		res, err := NewPriceService(q).GetPriceHistory(ctx, connect.NewRequest(&ntxv1.GetPriceHistoryRequest{
			Symbol: "CHCL", Days: c.days,
		}))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range res.Msg.Prices {
			got = append(got, p.BusinessDate)
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("got %v, want %v", got, c.want)
		}
	}
}
