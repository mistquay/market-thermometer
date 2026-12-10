package backtest

import (
	"context"
	"slices"
	"strings"
	"testing"

	"market-thermometer/internal/screen"
)

// fakeScreenMF 在 fakeMF 上按日期给出选股筛选结果，并记录被请求筛选的日期与条件。
type fakeScreenMF struct {
	*fakeMF
	allowed     map[string]map[string]bool
	screenCalls []string
	filters     []screen.Filter
}

func (f *fakeScreenMF) ScreenCodes(_ context.Context, date string, flt screen.Filter) (map[string]bool, error) {
	f.screenCalls = append(f.screenCalls, date)
	f.filters = append(f.filters, flt)
	return f.allowed[date], nil
}

func pickCodes(picks []MFPick) []string {
	out := make([]string, 0, len(picks))
	for _, p := range picks {
		out = append(out, p.Code)
	}
	return out
}

// 选股条件逐期按决策日截面过滤：只在决策日请求筛选，决策日之后的筛选结果不影响该期持仓。
func TestMultiFactorScreenAppliesPerDecisionDateOnly(t *testing.T) {
	days := mfDays(45) // 2025-01-02 起：1 月底与 2 月底各一个决策日
	base := &fakeMF{cross: map[string][]MFStock{}, bars: map[string][]MFBar{}, delisted: map[string]string{}}
	all := []MFStock{stock("A", .5), stock("B", .4), stock("C", .3), stock("D", .2), stock("E", .1), stock("F", 0)}
	for _, d := range days {
		base.cross[d] = all
	}
	for _, s := range all {
		base.bars[s.Code] = flatBars(days, nil, 10)
	}
	f := &fakeScreenMF{fakeMF: base, allowed: map[string]map[string]bool{}}
	// 每一天的筛选结果都不同：如果引擎用了决策日之后的筛选结果，持仓会变成 A/B/C。
	for i, d := range days {
		if i%2 == 0 {
			f.allowed[d] = map[string]bool{"C": true, "D": true, "E": true, "F": true}
		} else {
			f.allowed[d] = map[string]bool{"A": true, "B": true, "C": true}
		}
	}
	spec := mfSpec()
	spec.Screen = &screen.Filter{PEMax: new(20.0), Kind: "all"}
	res, err := RunMultiFactor(t.Context(), f, spec, days, benchOf(days))
	if err != nil {
		t.Fatal(err)
	}
	var decisions []string
	for _, r := range res.Rebalances {
		decisions = append(decisions, r.Decision)
	}
	if !slices.Equal(f.screenCalls, decisions) {
		t.Fatalf("screen requested on %v, want decision dates %v only", f.screenCalls, decisions)
	}
	for _, flt := range f.filters {
		if flt.Kind != "stock" || flt.PEMax == nil || *flt.PEMax != 20 {
			t.Fatalf("filter passed to data source: %+v", flt)
		}
	}
	for i, r := range res.Rebalances {
		allowed := f.allowed[r.Decision]
		if r.Universe != len(allowed) {
			t.Errorf("rebalance %d universe=%d want %d", i, r.Universe, len(allowed))
		}
		for _, code := range pickCodes(r.Picks) {
			if !allowed[code] {
				t.Errorf("rebalance %d on %s picked %s outside that day's screen %v", i, r.Decision, code, allowed)
			}
		}
	}
	if first := pickCodes(res.Rebalances[0].Picks); !slices.Equal(first, []string{"C", "D", "E"}) {
		t.Fatalf("first picks %v, want C/D/E from the decision-day screen", first)
	}
	if res.Spec.Screen == nil || !slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.Contains(w, "选股条件") }) {
		t.Fatalf("screen should be echoed and disclosed: spec=%+v warnings=%v", res.Spec.Screen, res.Warnings)
	}
}

// 空条件等价于不带条件：不请求筛选，结果完全一致（历史方案与回测结果不变）。
func TestMultiFactorEmptyScreenIsNoop(t *testing.T) {
	days := mfDays(45)
	base := &fakeMF{cross: map[string][]MFStock{}, bars: map[string][]MFBar{}, delisted: map[string]string{}}
	for _, d := range days {
		base.cross[d] = []MFStock{stock("A", .3), stock("B", .2), stock("C", .1), stock("D", -.1)}
	}
	for _, c := range []string{"A", "B", "C", "D"} {
		base.bars[c] = flatBars(days, map[int]float64{10: 11, 20: 12}, 10)
	}
	plain, err := RunMultiFactor(t.Context(), base, mfSpec(), days, benchOf(days))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeScreenMF{fakeMF: base}
	spec := mfSpec()
	spec.Screen = &screen.Filter{Kind: "stock"}
	res, err := RunMultiFactor(t.Context(), f, spec, days, benchOf(days))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.screenCalls) != 0 || res.Spec.Screen != nil {
		t.Fatalf("empty screen must be dropped: calls=%v spec=%+v", f.screenCalls, res.Spec.Screen)
	}
	if !slices.Equal(res.Equity, plain.Equity) || !slices.Equal(res.Warnings, plain.Warnings) {
		t.Fatalf("empty screen changed the result")
	}
}

// 方案带筛选条件而数据源不支持时报错，不静默忽略。
func TestMultiFactorScreenRequiresScreenerSource(t *testing.T) {
	days := mfDays(30)
	base := &fakeMF{cross: map[string][]MFStock{}, bars: map[string][]MFBar{}, delisted: map[string]string{}}
	spec := mfSpec()
	spec.Screen = &screen.Filter{PEMax: new(20.0)}
	if _, err := RunMultiFactor(t.Context(), base, spec, days, benchOf(days)); err == nil {
		t.Fatal("screen on a source without ScreenCodes must fail")
	}
	if _, err := MultiFactorCross(t.Context(), base, spec, days[0]); err == nil {
		t.Fatal("MultiFactorCross must fail without ScreenCodes")
	}
}

func TestMultiFactorScreenValidation(t *testing.T) {
	base := func(f screen.Filter) MultiFactorSpec {
		return MultiFactorSpec{From: "2025-01-01", Weights: map[string]float64{"value": 1}, Screen: &f}
	}
	for name, f := range map[string]screen.Filter{
		"基金":       {Kind: "fund", PEMax: new(10.0)},
		"成交额应走均额":  {AmtMin: new(1000.0)},
		"MA200 取值": {AboveMA200: "yes"},
	} {
		s := base(f)
		if s.Validate() == nil {
			t.Errorf("%s: accepted %+v", name, f)
		}
	}
	s := base(screen.Filter{Kind: "all", Industry: " 银行 ", MVMin: new(50.0)})
	if err := s.Validate(); err != nil || s.Screen.Kind != "stock" || s.Screen.Industry != "银行" {
		t.Fatalf("normalized screen: %+v %v", s.Screen, err)
	}
	if s.maxDecisions() != MaxMultiFactorScreenDecisions {
		t.Fatalf("screen decision cap = %d", s.maxDecisions())
	}
	// 带条件时调仓次数上限更低：约 5 年月频超过上限，直接报错而不是等到超时。
	days := mfDays(260 * 5)
	f := &fakeScreenMF{fakeMF: &fakeMF{cross: map[string][]MFStock{}, bars: map[string][]MFBar{}, delisted: map[string]string{}}}
	spec := mfSpec()
	spec.Screen = &screen.Filter{PEMax: new(20.0)}
	if _, err := RunMultiFactor(t.Context(), f, spec, days, benchOf(days)); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("decision cap error = %v", err)
	}
	if len(f.screenCalls) != 0 {
		t.Fatal("cap must be checked before any screening")
	}
}
