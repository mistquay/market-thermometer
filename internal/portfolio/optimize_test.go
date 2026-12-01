package portfolio

import (
	"math"
	"testing"
	"time"
)

func TestRiskParityBalancesContributionsAndCappedSolutionsAreFeasible(t *testing.T) {
	cov := [][]float64{{.04, .006, -.006}, {.006, .09, .011}, {-.006, .011, .16}}
	mu := []float64{.07, .15, .19}
	seed := []float64{1.0 / 3, 1.0 / 3, 1.0 / 3}
	w := riskParity(cov, seed)
	check := func(weights []float64, limit float64) {
		t.Helper()
		var total float64
		for _, weight := range weights {
			if weight < 0 || weight > limit+1e-10 {
				t.Fatalf("weight outside its bounds: %v", weights)
			}
			total += weight
		}
		if math.Abs(total-1) > 1e-10 {
			t.Fatalf("weights sum to %v: %v", total, weights)
		}
	}
	check(w, 1)
	varW := quadratic(cov, w, make([]float64, len(w)))
	for i := range w {
		if math.Abs(w[i]*dot(cov[i], w)/varW-1.0/3) > 1e-7 {
			t.Fatalf("risk contributions did not converge: %v", w)
		}
	}
	minimum := optimizeWeighted(mu, cov, .45, seed, false)
	maximum := optimizeWeighted(mu, cov, .45, minimum, true)
	check(minimum, .45)
	check(maximum, .45)
	if point(mu, cov, minimum).Vol >= point(mu, cov, seed).Vol || *point(mu, cov, maximum).Sharpe <= *point(mu, cov, minimum).Sharpe {
		t.Fatalf("optimization did not improve its objectives: min=%v max=%v", minimum, maximum)
	}
}

func TestAdvancedPortfolioUsesCommonPricesAndSamplesDeterministically(t *testing.T) {
	in := Input{Bench: map[string]float64{}, Assets: []Asset{
		{Key: "a", Weight: .6, Prices: map[string]float64{}}, {Key: "b", Weight: .4, Prices: map[string]float64{}}, {Key: "missing", Weight: 1},
	}}
	for i := range 80 {
		date := time.Date(2024, 1, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		in.Calendar = append(in.Calendar, date)
		in.Bench[date] = 100 + float64(i)
		in.Assets[0].Prices[date] = 50 + float64(i) + 2*math.Sin(float64(i))
		if i != 30 {
			in.Assets[1].Prices[date] = 80 + float64(i)/2 + 4*math.Sin(float64(i)/2)
		}
	}
	result, err := AnalyzeAdvanced(in, .65)
	if err != nil || result.Allocation.Samples != 78 || len(result.Allocation.Assets) != 2 || len(result.Allocation.Missing) != 1 || len(result.Allocation.Cloud) != 300 || len(result.Allocation.Allocations) != 4 {
		t.Fatalf("unexpected analysis: %+v (%v)", result.Allocation, err)
	}
	a := result.Allocation
	if a.Corr[0][0] == nil || *a.Corr[0][0] != 1 || *a.Corr[0][1] != *a.Corr[1][0] {
		t.Fatalf("correlation matrix: %v", a.Corr)
	}
	for _, other := range a.Cloud {
		if *other.Sharpe > *a.Allocations[3].Sharpe+1e-8 {
			t.Fatalf("sample Sharpe exceeds optimized result: %v vs %v", *other.Sharpe, *a.Allocations[3].Sharpe)
		}
	}
	second, err := AnalyzeAdvanced(in, .65)
	if err != nil || a.Cloud[10].Vol != second.Allocation.Cloud[10].Vol || a.Cloud[10].Ret != second.Allocation.Cloud[10].Ret {
		t.Fatal("frontier samples changed between identical runs")
	}
	if _, err := AnalyzeAdvanced(in, .45); err == nil {
		t.Fatal("accepted a cap that cannot sum to 100%")
	}
}
