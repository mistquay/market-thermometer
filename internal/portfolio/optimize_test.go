package portfolio

import (
	"math"
	"testing"
	"time"

	"market-thermometer/internal/perf"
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

func TestCovarianceShrinkageStabilizesCollinearReturns(t *testing.T) {
	daily := [][]float64{{.01, -.01, .02, -.02}, {.02, -.02, .04, -.04}}
	cov := [][]float64{{0, 0}, {0, 0}}
	for i := range daily {
		for j := range daily {
			cov[i][j] = perf.CNPeriods * covariance(daily[i], daily[j])
		}
	}
	shrinkCovariance(daily, cov)
	if cov[0][0]*cov[1][1]-cov[0][1]*cov[1][0] <= 0 || cov[0][1] != cov[1][0] {
		t.Fatalf("expected symmetric positive definite covariance: %v", cov)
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

func TestAllAllocationMethodsRespectSingleAssetCap(t *testing.T) {
	in := Input{Bench: map[string]float64{}}
	for i := range 4 {
		in.Assets = append(in.Assets, Asset{Key: string(rune('a' + i)), Weight: .25, Prices: map[string]float64{}})
	}
	for i := range 60 {
		date := time.Date(2025, 1, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		in.Calendar = append(in.Calendar, date)
		in.Bench[date] = 100 + float64(i)/10
		for j := range in.Assets {
			amplitude := .01
			if j > 0 {
				amplitude = float64(j + 2)
			}
			in.Assets[j].Prices[date] = 100 + float64(i)/10 + amplitude*math.Sin(float64(i)/float64(j+1))
		}
	}
	const cap = .3
	result, err := AnalyzeAdvanced(in, cap)
	if err != nil || len(result.Allocation.Allocations) != 4 {
		t.Fatalf("allocation failed: %v", err)
	}
	for _, allocation := range result.Allocation.Allocations {
		var total float64
		for _, weight := range allocation.Weights {
			if weight < 0 || weight > cap+1e-10 {
				t.Errorf("%s assigned %.4f above cap %.2f", allocation.Method, weight, cap)
			}
			total += weight
		}
		if math.Abs(total-1) > 1e-10 {
			t.Errorf("%s weights sum to %.12f", allocation.Method, total)
		}
	}
}

func TestRiskWeightCapPreservesRelativeWeightsAfterCapping(t *testing.T) {
	raw := []float64{.8, .1, .06, .04}
	out := make([]float64, len(raw))
	projectRiskWeights(raw, out, .3)
	want := []float64{.3, .3, .24, .16}
	for i := range want {
		if math.Abs(out[i]-want[i]) > 1e-9 {
			t.Fatalf("risk weight projection = %v, want %v", out, want)
		}
	}
}
