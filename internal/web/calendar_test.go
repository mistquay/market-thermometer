package web

import (
	"math"
	"testing"

	"market-thermometer/internal/store"
)

func TestEqualSectorWeightUsesFloatingPointDivision(t *testing.T) {
	if got := equalSectorWeight(3); got < 0.333 || got > 0.334 {
		t.Fatalf("weight = %v, want one third", got)
	}
}

func TestBrinsonAttributionSatisfiesActiveReturnIdentity(t *testing.T) {
	retA, retB, retC := 0.10, 0.00, 0.20
	items := []store.SectorETFRow{
		{Code: "A", Category: "甲", Ret20D: &retA},
		{Code: "B", Category: "乙", Ret20D: &retB},
		{Code: "C", Category: "丙", Ret20D: &retC},
	}
	holdings := []store.PortfolioItem{
		{Kind: store.SecFund, Code: "A", Weight: 0.6},
		{Kind: store.SecFund, Code: "B", Weight: 0.3},
		{Kind: store.SecFund, Code: "C", Weight: 0.1},
	}
	rows, benchmark := computeBrinson(items, holdings)
	var portfolioReturn, allocation, selection, interaction, benchmarkWeight float64
	for _, row := range rows {
		portfolioReturn += row.PortfolioWeight * row.PortfolioReturn
		benchmarkWeight += row.BenchmarkWeight
		allocation += row.AllocationEffect
		selection += row.SelectionEffect
		interaction += row.InteractionEffect
	}
	if math.Abs(benchmarkWeight-1) > 1e-12 {
		t.Fatalf("benchmark weights = %v, want 1", benchmarkWeight)
	}
	if math.Abs(allocation+selection+interaction-(portfolioReturn-benchmark)) > 1e-9 {
		t.Fatalf("Brinson identity failed: allocation=%v selection=%v interaction=%v portfolio=%v benchmark=%v", allocation, selection, interaction, portfolioReturn, benchmark)
	}
}

func TestBrinsonDoesNotCreateSelectionEffectForUnheldCategory(t *testing.T) {
	retA, retB := 0.10, 0.20
	rows, _ := computeBrinson([]store.SectorETFRow{
		{Code: "A", Category: "甲", Ret20D: &retA},
		{Code: "B", Category: "乙", Ret20D: &retB},
	}, []store.PortfolioItem{{Kind: store.SecFund, Code: "A", Weight: 1}})
	for _, row := range rows {
		if row.Category == "乙" && (row.SelectionEffect != 0 || row.InteractionEffect != 0) {
			t.Fatalf("unheld category has false active effects: %+v", row)
		}
	}
}

func TestBrinsonUsesTotalBenchmarkForCategoryWithoutReturn(t *testing.T) {
	retA := 0.10
	rows, benchmark := computeBrinson([]store.SectorETFRow{
		{Code: "A", Category: "甲", Ret20D: &retA},
		{Code: "B", Category: "乙"},
	}, []store.PortfolioItem{{Kind: store.SecFund, Code: "B", Weight: 1}})
	for _, row := range rows {
		if row.Category == "乙" && (row.BenchmarkWeight != 0.5 || row.BenchmarkReturn != benchmark) {
			t.Fatalf("missing category benchmark = %+v, total=%v", row, benchmark)
		}
	}
}

func TestBrinsonPartialNilReturnsUseAllETFCountWithinValidCategories(t *testing.T) {
	retA1, retA2, retB := 0.10, 0.20, 0.00
	rows, benchmark := computeBrinson([]store.SectorETFRow{
		{Code: "A1", Category: "甲", Ret20D: &retA1},
		{Code: "A2", Category: "甲"},
		{Code: "A3", Category: "甲", Ret20D: &retA2},
		{Code: "B1", Category: "乙", Ret20D: &retB},
	}, []store.PortfolioItem{
		{Kind: store.SecFund, Code: "A1", Weight: 0.5},
		{Kind: store.SecFund, Code: "B1", Weight: 0.5},
	})
	if math.Abs(benchmark-0.1125) > 1e-12 {
		t.Fatalf("partial-nil benchmark = %v, want 0.1125", benchmark)
	}
	var portfolioReturn, effects float64
	for _, row := range rows {
		portfolioReturn += row.PortfolioWeight * row.PortfolioReturn
		effects += row.AllocationEffect + row.SelectionEffect + row.InteractionEffect
	}
	if math.Abs(effects-(portfolioReturn-benchmark)) > 1e-9 {
		t.Fatalf("partial-nil Brinson identity failed: effects=%v portfolio=%v benchmark=%v", effects, portfolioReturn, benchmark)
	}
}

func TestBrinsonReturnsEmptyPortfolioRowsWhenWeightsAreZero(t *testing.T) {
	ret := 0.1
	rows, _ := computeBrinson([]store.SectorETFRow{{Code: "A", Category: "甲", Ret20D: &ret}}, []store.PortfolioItem{{Kind: store.SecFund, Code: "A", Weight: 0}})
	if len(rows) != 0 {
		t.Fatalf("zero-weight portfolio should have no attribution rows: %+v", rows)
	}
}

func TestPortfolioWeightWarningSkipsEmptyPortfolio(t *testing.T) {
	if got := portfolioWeightWarning(0, nil); got != "" {
		t.Fatalf("empty portfolio warning = %q, want empty", got)
	}
	if got := portfolioWeightWarning(0, []store.PortfolioItem{{Code: "A"}}); got == "" {
		t.Fatal("non-empty zero-weight portfolio should be warned")
	}
}

func TestCorporateEventCSVRejectsPrefixedSecurityCode(t *testing.T) {
	if _, err := parseCorporateEventCSVRow([]string{"stock", "sh600519", "earnings", "2026-12-15", "年报"}); err == nil {
		t.Fatal("prefixed security codes must be rejected")
	}
}

func TestCalendarDateUsesShanghaiDayBoundary(t *testing.T) {
	if got := calendarDate(1796054400); got != "2026-12-01" {
		t.Fatalf("calendar date = %s, want Shanghai date 2026-12-01", got)
	}
}
