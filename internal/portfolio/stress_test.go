package portfolio

import (
	"math"
	"testing"
)

func TestStressUsesObservedWindowsAndMeasuresRecoveryBeyondTheTrough(t *testing.T) {
	dates := []string{"2015-06-12", "2015-07-06", "2015-08-26", "2015-09-01", "2015-09-07", "2024-01-02", "2024-01-15", "2024-02-07", "2024-02-29"}
	in := Input{
		Start: "2024-01-01", Calendar: dates, Bench: map[string]float64{},
		Assets: []Asset{{Key: "a", Weight: .7, Prices: map[string]float64{}}, {Key: "b", Weight: .3, Prices: map[string]float64{}}},
	}
	for i, date := range dates {
		in.Assets[0].Prices[date] = []float64{100, 60, 80, 90, 105, 100, 80, 90, 102}[i]
		in.Assets[1].Prices[date] = []float64{100, 90, 95, 110, 120, 100, 94, 96, 103}[i]
		in.Bench[date] = []float64{3000, 2700, 2800, 2900, 3020, 3000, 2950, 2980, 3010}[i]
	}
	out, err := AnalyzeAdvanced(in, 1)
	if err != nil || len(out.Stress) != 6 {
		t.Fatalf("stress windows: %v (%v)", out.Stress, err)
	}
	crash := out.Stress[0]
	if crash.Portfolio == nil || math.Abs(crash.Portfolio.Return+.155) > 1e-10 || math.Abs(crash.Portfolio.MaxDrawdown+.31) > 1e-10 || crash.Portfolio.RecoveryDays == nil || *crash.Portfolio.RecoveryDays != 3 {
		t.Fatalf("2015 drawdown or recovery: %+v", crash.Portfolio)
	}
	if out.Stress[1].Portfolio != nil || out.Stress[3].Benchmark != nil {
		t.Fatal("empty historical windows should not fabricate results")
	}
	latest := out.Stress[5]
	if latest.From != "2024-01-02" || latest.To != "2024-01-15" || latest.Portfolio.RecoveryDays == nil || *latest.Portfolio.RecoveryDays != 2 {
		t.Fatalf("recent maximum drawdown: %+v", latest)
	}
	empty, err := AnalyzeAdvanced(Input{}, 1)
	if err != nil || empty.Allocation.Note == "" || len(empty.Stress) != 6 {
		t.Fatalf("empty data should yield available-state feedback: %+v (%v)", empty, err)
	}
}
