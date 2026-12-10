package engine

import (
	"math"
	"testing"
)

func tierDays(tiers ...string) []Day {
	out := make([]Day, len(tiers))
	for i, tier := range tiers {
		out[i] = Day{Date: "2026-01-" + string(rune('0'+i/10)) + string(rune('0'+i%10)), Tier: tier}
	}
	return out
}

func TestPositionRuleKeepsLegacyVersions(t *testing.T) {
	// 空规则不进 JSON：历史参数集（含测试机上的生效参数）的版本哈希不变，上线战绩不会因此清零。
	if got := DefaultParams().Version(); got != "2e25ec8fa373" {
		t.Fatalf("DefaultParams version changed: %s", got)
	}
	if got := LegacyCalibratedParams().Version(); got != "a465e921f38f" {
		t.Fatalf("legacy calibrated version changed: %s", got)
	}
	if CalibratedParams().Version() == LegacyCalibratedParams().Version() || CalibratedParams().Position.Rule != PositionRuleValuation {
		t.Fatal("new default must use the valuation rule")
	}
	if err := CalibratedParams().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := DefaultParams()
	bad.Position.Rule = "nope"
	if bad.Validate() == nil {
		t.Fatal("unknown rule must be rejected")
	}
}

func TestValuationWeightsHoldThroughFair(t *testing.T) {
	days := tierDays(TierFair, TierCheap, TierFair, TierExpensive, TierFair, "", TierCheap)
	got := ValuationWeights(days)
	want := []float64{0, 1, 1, 0, 0, 0, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("weights = %v, want %v", got, want)
		}
	}
}

func TestLayeredWeightsAndAdviceAgree(t *testing.T) {
	pp := PositionParams{BaseCheap: 0.8, BaseFair: 0.5, BaseExpensive: 0.2, Step: 0.2}
	days := tierDays(TierFair, TierCheap, TierCheap, TierExpensive)
	events := []Event{
		{Idx: 1, Date: days[1].Date, Type: EvBuyDip},
		{Idx: 2, Date: days[2].Date, Type: EvBuyDip, Observe: true}, // 观察信号不加仓
		{Idx: 3, Date: days[3].Date, Type: EvSellPeak},
	}
	got := LayeredWeights(days, events, pp)
	want := []float64{0.5, 1, 1, 0}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("layered = %v, want %v", got, want)
		}
	}
	advice, ok := CurrentAdvice(days, events, pp)
	if !ok || math.Abs(advice.Weight-got[len(got)-1]) > 1e-9 || advice.Overlay != -0.2 || advice.LastSignal != days[3].Date+" 顶部信号" {
		t.Fatalf("advice = %+v", advice)
	}
	if w := PositionWeights(days, events, pp); w[1] != 1 {
		t.Fatalf("PositionWeights layered = %v", w)
	}
}

func TestCurrentAdviceValuationRule(t *testing.T) {
	pp := CalibratedParams().Position
	days := tierDays(TierFair, TierCheap, TierFair, TierFair)
	advice, ok := CurrentAdvice(days, []Event{{Date: days[2].Date, Type: EvSellPeak}}, pp)
	// 只看估值：温度计信号不影响仓位；合理档维持便宜档的满仓
	if !ok || advice.Weight != 1 || advice.Overlay != 0 || advice.Tier != TierFair || advice.LastSignal != days[1].Date+" 进入便宜档" {
		t.Fatalf("advice = %+v", advice)
	}
	weights := PositionWeights(days, nil, pp)
	if weights[len(weights)-1] != advice.Weight {
		t.Fatalf("advice %v must equal the backtested rule %v", advice.Weight, weights)
	}
	days = append(days, Day{Date: "2026-02-01", Tier: TierExpensive}, Day{Date: "2026-02-02", Tier: TierFair})
	if advice, _ := CurrentAdvice(days, nil, pp); advice.Weight != 0 || advice.LastSignal != "2026-02-01 进入昂贵档" {
		t.Fatalf("after expensive = %+v", advice)
	}
	if _, ok := CurrentAdvice(tierDays(TierCheap, ""), nil, pp); ok {
		t.Fatal("unknown tier must not give advice")
	}
}
