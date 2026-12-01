package perf

import (
	"math"
	"testing"
)

func TestRiskRatiosUseCommonConventions(t *testing.T) {
	nav := []float64{100, 110, 99}
	benchmark := []float64{100, 100, 100}
	got := Analyze(nav, benchmark, Config{Turnover: []float64{0.5, 0, 0.4}})
	close := func(a, b float64) bool { return math.Abs(a-b) < 1e-12 }
	dailyRF := 0.02 / 242
	sharpe := -dailyRF / math.Sqrt(.02) * math.Sqrt(242)
	sortino := -dailyRF / math.Sqrt(math.Pow(.1+dailyRF, 2)/2) * math.Sqrt(242)
	if !close(got.CAGR, math.Pow(.99, 121)-1) || !close(got.MaxDD, -.1) || got.Sharpe == nil || !close(*got.Sharpe, sharpe) || got.Sortino == nil || !close(*got.Sortino, sortino) {
		t.Fatalf("annualization or downside ratios differ: %+v", got)
	}
	if got.Calmar == nil || !close(*got.Calmar, got.CAGR/.1) || got.InformationRatio == nil || !close(*got.InformationRatio, 0) || got.Turnover == nil || !close(*got.Turnover, .9) {
		t.Fatalf("calmar, information ratio or turnover differ: %+v", got)
	}
	if crypto := Analyze(nav, nil, Config{Periods: CryptoPeriods}); !close(crypto.CAGR, math.Pow(.99, 182.5)-1) {
		t.Fatalf("crypto annual return: %v", crypto.CAGR)
	}
}

func TestBondYieldsUsePriorSessionAvailability(t *testing.T) {
	nav := []float64{100, 101, 100}
	dates := []string{"2026-11-23", "2026-11-24", "2026-11-25"}
	base := Analyze(nav, nil, Config{})
	future := Analyze(nav, nil, Config{Dates: dates, BondYields: []BondYield{{Date: "2026-11-25", Rate: .5}}})
	if base.Sharpe == nil || future.Sharpe == nil || *base.Sharpe != *future.Sharpe {
		t.Fatal("the ending session's yield changed past returns")
	}
	available := Analyze(nav, nil, Config{Dates: dates, BondYields: []BondYield{{Date: "2026-11-23", Rate: .05}}})
	if available.Sharpe == nil || *available.Sharpe >= *base.Sharpe {
		t.Fatal("the locally available higher yield should reduce excess return")
	}
}
