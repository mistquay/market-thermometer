package web

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/market"
)

type normalizeTextSlice []string

func (normalizeTextSlice) MarshalText() ([]byte, error) {
	return []byte("text"), nil
}

func TestTemperatureLabRejectsConcurrentRuns(t *testing.T) {
	busy, idle := &Server{}, &Server{}
	busy.temperatureLabMu.Lock()
	defer busy.temperatureLabMu.Unlock()
	post := func(s *Server) int {
		w := httptest.NewRecorder()
		s.temperatureLab(w, httptest.NewRequest(http.MethodPost, "/api/backtest/temperature-lab", strings.NewReader("not json")))
		return w.Code
	}
	if code := post(busy); code != http.StatusConflict {
		t.Fatalf("second run on the same server: %d, want 409", code)
	}
	// 锁属于 Server 实例：另一个实例（如并行测试）不受影响，照常校验参数。
	if code := post(idle); code != http.StatusBadRequest {
		t.Fatalf("run on another server: %d, want 400", code)
	}
}

func TestTemperatureLabGridBoundAndPendingParams(t *testing.T) {
	base := engine.DefaultParams()
	base.ValuationMode = engine.ValuationNeutral
	g := normalizeTemperatureGrid(temperatureLabGrid{BaseCheap: []float64{.2, .4}, BaseFair: []float64{.5}, BaseExpensive: []float64{.1}, Step: []float64{.1}, CheapBelow: []float64{20, 30}, ExpensiveAbove: []float64{70}, EMASpan: []int{1}, Smoothing: []string{"ema"}}, base)
	if got := gridSize(g); got != 4 {
		t.Fatalf("grid size = %d, want 4", got)
	}
	seen := 0
	forEachTemperatureParams(g, base, func(p engine.Params) bool {
		seen++
		if p.Position.BaseCheap != .2 && p.Position.BaseCheap != .4 {
			t.Fatalf("unexpected candidate: %+v", p.Position)
		}
		return true
	})
	if seen != 4 {
		t.Fatalf("visited %d candidates, want 4", seen)
	}
	if err := context.Cause(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTemperatureLabBuildsContinuousOutOfSampleCurve(t *testing.T) {
	var curve temperatureLabCurve
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-01", "2024-01-02"}, Close: []float64{100, 110}}, backtest.Strategy{Equity: []float64{1, 1.2}})
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-02", "2024-01-03"}, Close: []float64{110, 99}}, backtest.Strategy{Equity: []float64{1, 0.8}})
	if len(curve.Dates) != 3 || len(curve.Equity) != 3 || len(curve.Benchmark) != 3 || curve.Dates[2] != "2024-01-03" || curve.Equity[2] != 0.96 {
		t.Fatalf("curve=%+v", curve)
	}
	wantBenchmark := []float64{1, 1.1, 0.99}
	for i, want := range wantBenchmark {
		if curve.Benchmark[i] == nil || math.Abs(*curve.Benchmark[i]-want) > 1e-12 {
			t.Fatalf("benchmark[%d]=%v, want %v: %v", i, curve.Benchmark[i], want, curve.Benchmark)
		}
	}
	if got := *curve.Benchmark[len(curve.Benchmark)-1] / *curve.Benchmark[0] - 1; math.Abs(got-(-0.01)) > 1e-12 {
		t.Fatalf("benchmark total return=%v, want -0.01", got)
	}
}

func TestTemperatureLabDropsOverlappingWindowFirstPoint(t *testing.T) {
	var curve temperatureLabCurve
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-01", "2024-01-02"}, Benchmark: []float64{1, 1.1}}, backtest.Strategy{Equity: []float64{1, 1.2}})
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-02", "2024-01-03"}, Benchmark: []float64{1, 0.9}}, backtest.Strategy{Equity: []float64{1.1, 0.8}})
	if len(curve.Dates) != 3 || curve.Dates[1] != "2024-01-02" || curve.Dates[2] != "2024-01-03" || curve.Equity[1] != 1.2 {
		t.Fatalf("overlapping first point was not dropped: %+v", curve)
	}
}

func TestTemperatureLabMarksGapsBetweenOutOfSampleWindows(t *testing.T) {
	var curve temperatureLabCurve
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-01", "2024-01-02"}, Benchmark: []float64{1, 1.1}}, backtest.Strategy{Equity: []float64{1, 1.2}})
	appendTemperatureGap(&curve)
	if len(curve.Breaks) != 1 || curve.Breaks[0] != 2 {
		t.Fatalf("gap marker = %+v, want break before index 2", curve.Breaks)
	}
}

func TestTemperatureLabMarksMismatchedWindowAsGap(t *testing.T) {
	var curve temperatureLabCurve
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-01", "2024-01-02"}, Benchmark: []float64{1, 1.1}}, backtest.Strategy{Equity: []float64{1, 1.2}})
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-03", "2024-01-04"}, Benchmark: []float64{1, 1.1}}, backtest.Strategy{Equity: []float64{1.1}})
	if len(curve.Breaks) != 1 || curve.Breaks[0] != len(curve.Dates) {
		t.Fatalf("mismatched window gap = %+v, want break at %d", curve.Breaks, len(curve.Dates))
	}
}

func TestTemperatureLabMarksSkippedWindowAsGap(t *testing.T) {
	windows := []temperatureLabWindow{
		{testFrom: "2024-01-01", testTo: "2024-01-02"},
		{testFrom: "2024-01-03", testTo: "2024-01-04"},
		{testFrom: "2024-01-05", testTo: "2024-01-06"},
	}
	bests := []temperatureLabWindowBest{
		{version: "first", testResult: backtest.Result{Dates: []string{"2024-01-01", "2024-01-02"}, Benchmark: []float64{1, 1.1}}, test: backtest.Strategy{Equity: []float64{1, 1.2}}},
		{},
		{version: "third", testResult: backtest.Result{Dates: []string{"2024-01-05", "2024-01-06"}, Benchmark: []float64{1, 1.1}}, test: backtest.Strategy{Equity: []float64{1, 1.2}}},
	}
	curve := buildTemperatureLabOOSCurve(windows, bests)
	if len(curve.Breaks) != 1 || curve.Breaks[0] != 2 {
		t.Fatalf("skipped window gap = %+v, want break before index 2", curve.Breaks)
	}
}

func TestTemperatureLabKeepsBenchmarkAlignedWhenWindowHasNoData(t *testing.T) {
	curve := temperatureLabCurve{Dates: []string{}, Equity: []float64{}, Benchmark: []*float64{}, Breaks: []int{}}
	appendTemperatureCurve(&curve, backtest.Result{
		Dates: []string{"2024-01-01", "2024-01-02"},
	}, backtest.Strategy{Equity: []float64{1, 1.2}})
	if len(curve.Dates) != 2 || len(curve.Equity) != 2 || len(curve.Benchmark) != 2 {
		t.Fatalf("curve lengths dates=%d equity=%d benchmark=%d, want all 2", len(curve.Dates), len(curve.Equity), len(curve.Benchmark))
	}
	body, err := json.Marshal(curve)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"dates":["2024-01-01","2024-01-02"],"equity":[1,1.2],"benchmark":[null,null],"breaks":[]}` {
		t.Fatalf("curve JSON = %s, want aligned null benchmark values", body)
	}
}

func TestTemperatureLabKeepsWindowEndingOnLastDate(t *testing.T) {
	first, _ := time.Parse(time.DateOnly, "2024-01-01")
	last, _ := time.Parse(time.DateOnly, "2026-12-31")
	windows, incomplete := buildTemperatureLabWindows(first, last, 12, 12, 12)
	if incomplete {
		t.Fatal("a window ending on the last available date must not be marked incomplete")
	}
	if len(windows) != 2 || windows[1].testTo != "2026-12-31" {
		t.Fatalf("windows = %+v, want two complete windows ending 2026-12-31", windows)
	}
	partialLast, _ := time.Parse(time.DateOnly, "2026-06-30")
	_, incomplete = buildTemperatureLabWindows(first, partialLast, 12, 12, 12)
	if !incomplete {
		t.Fatal("a partially available test window must be marked incomplete")
	}
}

func TestTemperatureLabHeatmapKeepsBestCandidatePerCell(t *testing.T) {
	rows := []temperatureLabCandidate{
		{Version: "low", Score: 0.2, Params: engine.Params{Position: engine.PositionParams{BaseCheap: 0.2, BaseFair: 0.5}}},
		{Version: "high", Score: 0.8, Params: engine.Params{Position: engine.PositionParams{BaseCheap: 0.2, BaseFair: 0.5}}},
		{Version: "other", Score: 0.4, Params: engine.Params{Position: engine.PositionParams{BaseCheap: 0.4, BaseFair: 0.5}}},
	}
	points := buildTemperatureHeatmap(rows)
	if len(points) != 2 {
		t.Fatalf("heatmap cells = %d, want 2", len(points))
	}
	for _, point := range points {
		if point.X == 0.2 && (point.Value != 0.8 || point.Version != "high") {
			t.Fatalf("best candidate was not retained: %+v", point)
		}
	}
}

func TestTemperatureLabHeatmapKeepsEquivalentCandidateCells(t *testing.T) {
	base := engine.DefaultParams()
	rows := []temperatureLabCandidate{
		{Version: "a", Score: 1, Params: base},
		{Version: "b", Score: 1, Params: func() engine.Params { p := base; p.Position.BaseCheap = .7; return p }()},
	}
	_, points := prepareTemperatureLabResults(rows)
	if len(points) != 2 {
		t.Fatalf("heatmap cells after equivalent merge = %d, want 2", len(points))
	}
}

func TestTemperatureLabComputesCandidateDaysWithCandidateParams(t *testing.T) {
	base := engine.DefaultParams()
	base.ValuationMode = engine.ValuationPE
	base.ValuationWindow, base.ValuationMinW = 2, 1
	inputs := engine.Inputs{Dates: []string{"2026-01-01", "2026-01-02", "2026-01-03"}, Series: map[market.Role][]float64{
		market.RoleClose: {100, 100, 100}, market.RolePE: {10, 20, 10}, market.RoleBondY10: {2, 2, 2},
	}}
	first := engine.Compute(inputs, base)
	base.CheapBelow, base.ExpensiveAbove = 10, 40
	second := engine.Compute(inputs, base)
	if first[1].Tier == second[1].Tier {
		t.Fatalf("candidate valuation thresholds must affect computed tier: first=%+v second=%+v", first, second)
	}
}

func TestTemperatureLabBacktestUsesCandidateDaysForLayeredPosition(t *testing.T) {
	base := engine.DefaultParams()
	base.ValuationMode = engine.ValuationPE
	base.ValuationWindow, base.ValuationMinW = 2, 1
	inputs := engine.Inputs{Dates: []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04"}, Series: map[market.Role][]float64{
		market.RoleClose: {100, 110, 100, 120}, market.RolePE: {10, 10, 100, 100}, market.RoleBondY10: {2, 2, 2, 2},
	}}
	first, second := base, base
	first.CheapBelow, first.ExpensiveAbove = 60, 80
	second.CheapBelow, second.ExpensiveAbove = 40, 70
	cfg := backtest.DefaultConfig()
	cfg.ExecLag = 0 // 本用例只验证候选参数的影响，固定为信号日收盘成交
	cfg.From, cfg.To = "2026-01-02", "2026-01-04"
	cfg.Position = first.Position
	firstDays := engine.Compute(inputs, first)
	_, firstLayered := runTemperatureCandidateBacktest(firstDays, nil, cfg)
	cfg.Position = second.Position
	secondDays := engine.Compute(inputs, second)
	_, secondLayered := runTemperatureCandidateBacktest(secondDays, nil, cfg)
	if firstLayered.TotalRet == secondLayered.TotalRet {
		t.Fatalf("candidate-specific valuation tiers must affect layered backtest: first=%+v second=%+v", firstLayered, secondLayered)
	}
}

func TestTemperatureLabDetectsDataInertDimensions(t *testing.T) {
	base := engine.DefaultParams()
	rows := []temperatureLabCandidate{
		{Params: func() engine.Params {
			p := base
			p.Position.BaseCheap = .6
			p.Position.BaseExpensive = .2
			p.EMASpan = 3
			return p
		}(), OutSharpe: 1, OutReturn: .1, OutDrawdown: -.2},
		{Params: func() engine.Params {
			p := base
			p.Position.BaseCheap = .8
			p.Position.BaseExpensive = .2
			p.EMASpan = 3
			return p
		}(), OutSharpe: 2, OutReturn: .2, OutDrawdown: -.1},
		{Params: func() engine.Params {
			p := base
			p.Position.BaseCheap = .6
			p.Position.BaseExpensive = .3
			p.EMASpan = 3
			return p
		}(), OutSharpe: 1, OutReturn: .1, OutDrawdown: -.2},
		{Params: func() engine.Params {
			p := base
			p.Position.BaseCheap = .6
			p.Position.BaseExpensive = .2
			p.EMASpan = 5
			return p
		}(), OutSharpe: 1, OutReturn: .1, OutDrawdown: -.2},
	}
	grid := temperatureLabGrid{BaseCheap: []float64{.6, .8}, BaseExpensive: []float64{.2, .3}, EMASpan: []int{3, 5}}
	inert := detectInertDimensions(rows, grid)
	if len(inert) != 2 || inert[0] != "昂贵底仓" || inert[1] != "平滑窗口" {
		t.Fatalf("inert dimensions = %v, want [昂贵底仓 平滑窗口]", inert)
	}
}

func TestTemperatureLabDoesNotCallDimensionInertWithoutComparableGroups(t *testing.T) {
	base := engine.DefaultParams()
	rows := []temperatureLabCandidate{{
		Params: func() engine.Params {
			p := base
			p.Position.BaseCheap = .6
			return p
		}(),
		OutSharpe: 1,
	}}
	grid := temperatureLabGrid{BaseCheap: []float64{.6, .8}}
	if inert := detectInertDimensions(rows, grid); len(inert) != 0 {
		t.Fatalf("dimension without comparable candidate values must not be marked inert: %v", inert)
	}
}

func TestTemperatureLabMergesEquivalentCandidates(t *testing.T) {
	base := engine.DefaultParams()
	rows := []temperatureLabCandidate{
		{Version: "a", Params: base, OutSharpe: 1, OutReturn: .1, OutDrawdown: -.2, Score: .9},
		{Version: "b", Params: func() engine.Params { p := base; p.Position.BaseCheap = .7; return p }(), OutSharpe: 1, OutReturn: .1, OutDrawdown: -.2, Score: .8},
		{Version: "c", Params: func() engine.Params { p := base; p.Position.BaseCheap = .9; return p }(), OutSharpe: 2, OutReturn: .2, OutDrawdown: -.1, Score: .7},
	}
	merged := mergeEquivalentCandidates(rows)
	if len(merged) != 2 {
		t.Fatalf("merged candidates = %d, want 2", len(merged))
	}
	if merged[0].EquivalentCount != 2 || len(merged[0].EquivalentParams) != 2 || len(merged[0].EquivalentVersions) != 2 {
		t.Fatalf("equivalent metadata = %+v, want two parameter groups", merged[0])
	}
}

func TestTemperatureLabResponseUsesEmptyArraysForNestedSlices(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeJSON(recorder, 200, temperatureLabResponse{
		Candidates: []temperatureLabCandidate{{EquivalentParams: nil, EquivalentVersions: nil}},
		InertDims:  nil, Heatmap: nil,
		OOSCurve: temperatureLabCurve{Dates: nil, Equity: nil, Benchmark: nil, Breaks: nil},
	})
	var decoded map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"candidates", "inertDims", "heatmap"} {
		if decoded[key] == nil {
			t.Fatalf("%s encoded as null: %s", key, recorder.Body.String())
		}
	}
	oos, ok := decoded["oosCurve"].(map[string]any)
	if !ok {
		t.Fatalf("oosCurve missing: %s", recorder.Body.String())
	}
	for _, key := range []string{"dates", "equity", "benchmark", "breaks"} {
		if oos[key] == nil {
			t.Fatalf("oosCurve.%s encoded as null: %s", key, recorder.Body.String())
		}
	}
}

func TestNormalizeJSONSlicesPreservesJSONSpecialSlicesAndNestedNilSlices(t *testing.T) {
	type nested struct {
		Values []int `json:"values"`
	}
	type payload struct {
		Raw     json.RawMessage `json:"raw"`
		Bytes   []byte          `json:"bytes"`
		Values  []int           `json:"values"`
		Pointer *nested         `json:"pointer"`
		Map     map[string]any  `json:"map"`
		Any     any             `json:"any"`
	}
	recorder := httptest.NewRecorder()
	writeJSON(recorder, 200, payload{
		Pointer: &nested{},
		Map:     map[string]any{"values": []string(nil)},
		Any:     []int(nil),
	})
	if recorder.Code != 200 {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("normalized payload is not valid JSON: %v, body=%s", err, recorder.Body.String())
	}
	for _, test := range []struct {
		name string
		want string
	}{
		{name: "raw", want: "null"},
		{name: "bytes", want: "null"},
		{name: "values", want: "[]"},
		{name: "any", want: "[]"},
	} {
		if got := string(decoded[test.name]); got != test.want {
			t.Fatalf("%s = %s, want %s", test.name, got, test.want)
		}
	}
	var pointer map[string]json.RawMessage
	if err := json.Unmarshal(decoded["pointer"], &pointer); err != nil {
		t.Fatal(err)
	}
	if got := string(pointer["values"]); got != "[]" {
		t.Fatalf("pointer.values = %s, want []", got)
	}
	var nestedMap map[string]json.RawMessage
	if err := json.Unmarshal(decoded["map"], &nestedMap); err != nil {
		t.Fatal(err)
	}
	if got := string(nestedMap["values"]); got != "[]" {
		t.Fatalf("map.values = %s, want []", got)
	}
}

func TestNormalizeJSONSlicesReusesNonNilScalarSlices(t *testing.T) {
	input := []int{1, 2, 3}
	got, ok := normalizeListJSON(input).([]int)
	if !ok || len(got) != len(input) || &got[0] != &input[0] {
		t.Fatalf("normalized slice = %#v, want the original backing array", got)
	}
	text, ok := normalizeListJSON(normalizeTextSlice(nil)).(normalizeTextSlice)
	if !ok || text != nil {
		t.Fatalf("text marshaler slice = %#v, want nil value preserved", text)
	}
}

func TestTemperatureLabEvaluatesEachCandidateOnceAcrossWindows(t *testing.T) {
	base := engine.DefaultParams()
	base.ValuationMode = engine.ValuationPE
	base.ValuationWindow, base.ValuationMinW = 2, 1
	first, second := base, base
	first.CheapBelow, first.ExpensiveAbove = 60, 80
	second.CheapBelow, second.ExpensiveAbove = 40, 70
	inputs := engine.Inputs{Dates: []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05", "2026-01-06"}, Series: map[market.Role][]float64{
		market.RoleClose: {100, 110, 100, 120, 100, 130}, market.RolePE: {10, 10, 100, 100, 10, 10}, market.RoleBondY10: {2, 2, 2, 2, 2, 2},
	}}
	windows := []temperatureLabWindow{{trainFrom: "2026-01-01", trainTo: "2026-01-03", testFrom: "2026-01-03", testTo: "2026-01-06"}}
	calls := make(map[string]int)
	cfg := backtest.DefaultConfig()
	cfg.ExecLag = 0 // 本用例只验证候选参数的影响，固定为信号日收盘成交
	rows, _, err := evaluateTemperatureLabCandidates(context.Background(), cfg, []engine.Params{first, second}, windows, []string{"2026-01-03"}, func(p engine.Params) ([]engine.Day, []engine.Event) {
		calls[p.Version()]++
		days := engine.Compute(inputs, p)
		_, events := engine.RunSignals(days, p.SignalRules())
		return days, events
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(calls) != 2 {
		t.Fatalf("rows=%d calls=%v, want two candidates computed once", len(rows), calls)
	}
	if rows[0].OutReturn == rows[1].OutReturn {
		t.Fatalf("CheapBelow candidates must produce different OOS returns: %+v", rows)
	}
}

func TestTemperatureLabContextMessagesDistinguishTimeoutAndCancellation(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want string
	}{
		{name: "timeout", err: context.DeadlineExceeded, want: "参数搜索超出 2 分钟时限，请缩小网格"},
		{name: "cancel", err: context.Canceled, want: "参数搜索已取消"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := temperatureLabContextMessage(test.err); got != test.want {
				t.Fatalf("message = %q, want %q", got, test.want)
			}
		})
	}
}
