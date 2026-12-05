package store

import (
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestConfirmedDividendReplacesUndatedReportWithoutDoubleCounting(t *testing.T) {
	s := openTemp(t)
	ctx := t.Context()
	approximate := ds.CashDividend{Code: "600519", ExDate: "2026-10-28", CashPerShare: 4}
	confirmed := approximate
	confirmed.ReportDate = "2025-12-31"
	for _, row := range []ds.CashDividend{approximate, confirmed, approximate} {
		if err := s.SaveCashDividends(ctx, []ds.CashDividend{row}); err != nil {
			t.Fatal(err)
		}
	}
	actions, err := s.loadCorpActions(ctx, dateInt("2025-12-01"), dateInt("2026-12-01"))
	if err != nil {
		t.Fatal(err)
	}
	if got := actions.CashTTM("600519", "2026-12-01"); got != 4 {
		t.Fatalf("dividends: %v", got)
	}
}

func TestFundamentalSnapshotRespectsReportReleaseAndDividendDates(t *testing.T) {
	s := openTemp(t)
	ctx := t.Context()
	if err := s.UpsertStockList(ctx, []ds.Stock{{Code: "600519", Kind: ds.KindStock}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveStockBars(ctx, "mock", map[string][]ds.StockBar{"600519": {
		{Date: "2026-10-26", Close: 100, Mult: 1}, {Date: "2026-10-27", Close: 100, Mult: 1}, {Date: "2026-10-28", Close: 100, Mult: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFundamentals(ctx, []ds.Fundamental{{Code: "600519", ReportDate: "2026-09-30", Published: "2026-10-27", ROE: new(12.0), DebtRatio: new(33.0)}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCashDividends(ctx, []ds.CashDividend{
		{Code: "600519", ReportDate: "2025-12-31", ExDate: "2026-10-28", CashPerShare: 4},
		{Code: "600519", ReportDate: "2024-12-31", ExDate: "2025-10-15", CashPerShare: 5},
	}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := s.BuildScreenerSnapshotAt(ctx, "2026-10-27")
	if err != nil || len(rows) != 1 || rows[0].ROE != nil || rows[0].DivYieldTTM != nil {
		t.Fatalf("point-in-time snapshot: %+v, %v", rows, err)
	}
	rows, _, err = s.BuildScreenerSnapshotAt(ctx, "2026-10-28")
	if err != nil || len(rows) != 1 || rows[0].ROE == nil || *rows[0].ROE != 12 || rows[0].DivYieldTTM == nil || *rows[0].DivYieldTTM != 4 {
		t.Fatalf("reported snapshot: %+v, %v", rows, err)
	}
}
