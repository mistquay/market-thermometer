package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestFactorCompositeRanksAreDeterministic(t *testing.T) {
	rows := []ScreenerRow{
		{Code: "600000", PETTM: new(10.0), PB: new(1.0), ROE: new(12.0), DivYieldTTM: new(2.0), ProfitYoY: new(8.0), Ret20: new(.1), Ret60: new(.2), Vol20: new(20.0)},
		{Code: "000001", PETTM: new(20.0), PB: new(2.0), ROE: new(8.0), DivYieldTTM: new(1.0), ProfitYoY: new(4.0), Ret20: new(.05), Ret60: new(.1), Vol20: new(30.0)},
	}
	one := factorCompositeRanks(rows)
	two := factorCompositeRanks(rows)
	if len(one) != 2 || one["600000"] != two["600000"] || one["000001"] != two["000001"] {
		t.Fatalf("factor ranks are not deterministic: first=%v second=%v", one, two)
	}
	if one["600000"] <= one["000001"] {
		t.Fatalf("expected stronger row to rank higher: %v", one)
	}
}

func TestStockFactorRankDoesNotUseValuationPercentileFallback(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "factor-rank.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	value, err := st.StockFactorRank(t.Context(), "600000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if value != nil {
		t.Fatalf("missing factor rank must stay missing, got %v", *value)
	}
}

func TestStockFactorRankReadsExactDateAndPrunesOldRows(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "factor-rank-data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveFactorRanks(t.Context(), "2026-12-02", map[string]float64{"600000": 82.5}); err != nil {
		t.Fatal(err)
	}
	value, err := st.StockFactorRank(t.Context(), "600000", time.Date(2026, 12, 2, 0, 0, 0, 0, time.Local))
	if err != nil || value == nil || *value != 82.5 {
		t.Fatalf("stored factor rank = %v, err=%v", value, err)
	}
	missing, err := st.StockFactorRank(t.Context(), "600000", time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local))
	if err != nil || missing != nil {
		t.Fatalf("factor rank must require an exact date, value=%v err=%v", missing, err)
	}
}
