package web

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
)

// temperatureLabRequest 描述温度计专用参数网格。网格只在内存中运行，结果不会改变生效参数。
type temperatureLabRequest struct {
	From        string             `json:"from"`
	To          string             `json:"to"`
	TrainMonths int                `json:"trainMonths"`
	TestMonths  int                `json:"testMonths"`
	StepMonths  int                `json:"stepMonths"`
	CostBps     float64            `json:"costBps"`
	ExecLag     int                `json:"execLag"`
	Grid        temperatureLabGrid `json:"grid"`
}

type temperatureLabGrid struct {
	BaseCheap      []float64 `json:"baseCheap"`
	BaseFair       []float64 `json:"baseFair"`
	BaseExpensive  []float64 `json:"baseExpensive"`
	Step           []float64 `json:"step"`
	CheapBelow     []float64 `json:"cheapBelow"`
	ExpensiveAbove []float64 `json:"expensiveAbove"`
	EMASpan        []int     `json:"emaSpan"`
	Smoothing      []string  `json:"smoothing"`
}

type temperatureLabCandidate struct {
	Params           engine.Params `json:"params"`
	Version          string        `json:"version"`
	TrainSharpe      float64       `json:"trainSharpe"`
	TrainReturn      float64       `json:"trainReturn"`
	OutSharpe        float64       `json:"outSharpe"`
	OutReturn        float64       `json:"outReturn"`
	OutDrawdown      float64       `json:"outDrawdown"`
	StabilityPenalty float64       `json:"stabilityPenalty"`
	Score            float64       `json:"score"`
	Windows          int           `json:"windows"`
}

type temperatureLabHeatPoint struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Value   float64 `json:"value"`
	Version string  `json:"version"`
}

type temperatureLabCurve struct {
	Dates     []string  `json:"dates"`
	Equity    []float64 `json:"equity"`
	Benchmark []float64 `json:"benchmark"`
	Breaks    []int     `json:"breaks,omitempty"`
}

var temperatureLabMu sync.Mutex

func (s *Server) temperatureLab(w http.ResponseWriter, r *http.Request) {
	if !temperatureLabMu.TryLock() {
		writeErr(w, http.StatusConflict, "温度计实验室已有任务运行中")
		return
	}
	defer temperatureLabMu.Unlock()
	var req temperatureLabRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "温度计实验室参数无效")
		return
	}
	if req.TrainMonths == 0 {
		req.TrainMonths = 36
	}
	if req.TestMonths == 0 {
		req.TestMonths = 12
	}
	if req.StepMonths == 0 {
		req.StepMonths = req.TestMonths
	}
	if req.CostBps < 0 || req.CostBps > 200 || req.ExecLag < 0 || req.ExecLag > 1 {
		writeErr(w, http.StatusBadRequest, "成本或执行延迟超出范围")
		return
	}
	active, err := s.store.ActiveParams(r.Context(), s.now())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	grid := normalizeTemperatureGrid(req.Grid, active)
	count := gridSize(grid)
	if count == 0 || count > 2000 {
		writeErr(w, http.StatusBadRequest, "参数网格必须包含至少一组且不超过 2,000 组")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	inputs, _, err := job.LoadInputs(ctx, s.store, s.hub, market.CN, active)
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	days := engine.Compute(inputs, active)
	if len(days) == 0 {
		writeErr(w, http.StatusBadRequest, "尚未加载到可用行情")
		return
	}
	cfg := backtest.DefaultConfig()
	cfg.From, cfg.To, cfg.CostBps, cfg.ExecLag = req.From, req.To, req.CostBps, req.ExecLag
	if cfg.From == "" {
		cfg.From = days[0].Date
	}
	if req.TrainMonths <= 0 || req.TestMonths <= 0 || req.StepMonths < req.TestMonths || req.TrainMonths > 120 || req.TestMonths > 120 {
		writeErr(w, http.StatusBadRequest, "滚动训练和测试窗口须为 1–120 个月，步长至少等于测试窗口")
		return
	}
	// 先建立固定的滚动窗。每个测试窗只使用训练窗选出的参数，避免把全样本成绩冒充样本外成绩。
	firstDate := days[0].Date
	if cfg.From != "" && cfg.From > firstDate {
		firstDate = cfg.From
	}
	lastDate := days[len(days)-1].Date
	if cfg.To != "" && cfg.To < lastDate {
		lastDate = cfg.To
	}
	first, parseErr := time.Parse(time.DateOnly, firstDate)
	if parseErr != nil {
		writeErr(w, http.StatusBadRequest, "行情日期无效")
		return
	}
	type labWindow struct{ trainFrom, trainTo, testFrom, testTo string }
	var windows []labWindow
	for shift := 0; ; shift += req.StepMonths {
		trainFrom := first.AddDate(0, shift, 0)
		trainTo := first.AddDate(0, shift+req.TrainMonths, 0)
		testTo := first.AddDate(0, shift+req.TrainMonths+req.TestMonths, 0)
		if trainTo.Format(time.DateOnly) > lastDate || testTo.Format(time.DateOnly) > lastDate {
			break
		}
		trainFromS, trainToS := trainFrom.Format(time.DateOnly), trainTo.AddDate(0, 0, -1).Format(time.DateOnly)
		testFromS, testToS := trainTo.Format(time.DateOnly), testTo.AddDate(0, 0, -1).Format(time.DateOnly)
		windows = append(windows, labWindow{trainFromS, trainToS, testFromS, testToS})
	}
	if len(windows) == 0 {
		writeErr(w, http.StatusBadRequest, "历史行情不足以组成训练 3 年与测试 1 年窗口")
		return
	}
	resultsByVersion := make(map[string]*temperatureLabCandidate, count)
	eventsByVersion := make(map[string][]engine.Event, count)
	paramsByVersion := make(map[string]engine.Params, count)
	var oosCurve temperatureLabCurve
	previousTestTo := ""
	forEachTemperatureParams(grid, active, func(p engine.Params) bool {
		if ctx.Err() != nil {
			return false
		}
		if err := p.Validate(); err != nil {
			return true
		}
		candidateDays := engine.Compute(inputs, p)
		version := p.Version()
		_, events := engine.RunSignals(candidateDays, p.SignalRules())
		eventsByVersion[version], paramsByVersion[version] = events, p
		resultsByVersion[version] = &temperatureLabCandidate{Params: p, Version: version}
		return true
	})
	if err := ctx.Err(); err != nil {
		writeErr(w, http.StatusRequestTimeout, "参数搜索已取消")
		return
	}
	versions := make([]string, 0, len(eventsByVersion))
	for version := range eventsByVersion {
		versions = append(versions, version)
	}
	sort.Strings(versions)
	for _, window := range windows {
		bestVersion, bestTrainScore := "", math.Inf(-1)
		bestTest := backtest.Strategy{}
		for _, version := range versions {
			if err := ctx.Err(); err != nil {
				writeErr(w, http.StatusRequestTimeout, "参数搜索已取消")
				return
			}
			events := eventsByVersion[version]
			p := paramsByVersion[version]
			trainCfg, testCfg := cfg, cfg
			trainCfg.From, trainCfg.To, trainCfg.Position = window.trainFrom, window.trainTo, p.Position
			testCfg.From, testCfg.To, testCfg.Position = window.testFrom, window.testTo, p.Position
			train := findLayered(backtest.Run(days, events, trainCfg))
			score := derefFloat(train.Sharpe) - math.Abs(train.MaxDD)
			testResult := backtest.Run(days, events, testCfg)
			test := findLayered(testResult)
			row := resultsByVersion[version]
			row.Windows++
			row.TrainSharpe += derefFloat(train.Sharpe)
			row.TrainReturn += train.TotalRet
			row.OutSharpe += derefFloat(test.Sharpe)
			row.OutReturn += test.TotalRet
			row.OutDrawdown += test.MaxDD
			row.StabilityPenalty += math.Abs(derefFloat(train.Sharpe)-derefFloat(test.Sharpe)) * 0.1
			if score > bestTrainScore || (score == bestTrainScore && (bestVersion == "" || version < bestVersion)) {
				bestTrainScore, bestVersion, bestTest = score, version, test
			}
		}
		if bestVersion == "" {
			continue
		}
		testCfg := cfg
		testCfg.From, testCfg.To, testCfg.Position = window.testFrom, window.testTo, paramsByVersion[bestVersion].Position
		testResult := backtest.Run(days, eventsByVersion[bestVersion], testCfg)
		if previousTestTo != "" && temperatureLabHasGap(previousTestTo, window.testFrom) {
			appendTemperatureGap(&oosCurve)
		}
		appendTemperatureCurve(&oosCurve, testResult, bestTest)
		previousTestTo = window.testTo
	}
	results := make([]temperatureLabCandidate, 0, len(resultsByVersion))
	for _, row := range resultsByVersion {
		if row.Windows == 0 {
			continue
		}
		row.TrainSharpe /= float64(row.Windows)
		row.TrainReturn /= float64(row.Windows)
		row.OutSharpe /= float64(row.Windows)
		row.OutReturn /= float64(row.Windows)
		row.OutDrawdown /= float64(row.Windows)
		row.StabilityPenalty /= float64(row.Windows)
		row.Score = row.OutSharpe - math.Abs(row.OutDrawdown) - row.StabilityPenalty
		results = append(results, *row)
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].Version < results[j].Version
		}
		return results[i].Score > results[j].Score
	})
	heatmap := buildTemperatureHeatmap(results)
	if len(results) > 100 {
		results = results[:100]
	}
	activeEvents := func() []engine.Event { _, ev := engine.RunSignals(days, active.SignalRules()); return ev }()
	activeSharpe, activeReturn, activeDD := 0.0, 0.0, 0.0
	for _, window := range windows {
		c := cfg
		c.From, c.To, c.Position = window.testFrom, window.testTo, active.Position
		strategy := findLayered(backtest.Run(days, activeEvents, c))
		activeSharpe += derefFloat(strategy.Sharpe)
		activeReturn += strategy.TotalRet
		activeDD += strategy.MaxDD
	}
	if len(windows) > 0 {
		activeSharpe /= float64(len(windows))
		activeReturn /= float64(len(windows))
		activeDD /= float64(len(windows))
	}
	writeJSON(w, http.StatusOK, map[string]any{"activeVersion": active.Version(), "activeOutSharpe": activeSharpe, "activeOutReturn": activeReturn, "activeOutDrawdown": activeDD, "count": count, "windows": len(windows), "trainMonths": req.TrainMonths, "testMonths": req.TestMonths, "stepMonths": req.StepMonths, "candidates": results, "heatmap": heatmap, "oosCurve": oosCurve, "cancelable": true})
}

func buildTemperatureHeatmap(results []temperatureLabCandidate) []temperatureLabHeatPoint {
	best := make(map[[2]float64]temperatureLabHeatPoint)
	for _, row := range results {
		point := temperatureLabHeatPoint{X: row.Params.Position.BaseCheap, Y: row.Params.Position.BaseFair, Value: row.Score, Version: row.Version}
		key := [2]float64{point.X, point.Y}
		current, ok := best[key]
		if !ok || point.Value > current.Value || (point.Value == current.Value && point.Version < current.Version) {
			best[key] = point
		}
	}
	points := make([]temperatureLabHeatPoint, 0, len(best))
	for _, point := range best {
		points = append(points, point)
	}
	sort.Slice(points, func(i, j int) bool {
		if points[i].X == points[j].X {
			if points[i].Y == points[j].Y {
				return points[i].Version < points[j].Version
			}
			return points[i].Y < points[j].Y
		}
		return points[i].X < points[j].X
	})
	return points
}

func appendTemperatureCurve(curve *temperatureLabCurve, result backtest.Result, strategy backtest.Strategy) {
	if len(strategy.Equity) == 0 || len(result.Dates) != len(strategy.Equity) {
		return
	}
	// The strategy equity is already aligned to the test window. Rebase each
	// window to the prior endpoint so the returned series is a continuous OOS path.
	scale := 1.0
	if len(curve.Equity) > 0 && strategy.Equity[0] != 0 {
		scale = curve.Equity[len(curve.Equity)-1] / strategy.Equity[0]
	}
	benchmarkScale := 1.0
	if len(curve.Benchmark) > 0 && len(result.Benchmark) == len(result.Dates) && result.Benchmark[0] != 0 {
		benchmarkScale = curve.Benchmark[len(curve.Benchmark)-1] / result.Benchmark[0]
	}
	for i, value := range strategy.Equity {
		date := result.Dates[i]
		curve.Dates = append(curve.Dates, date)
		curve.Equity = append(curve.Equity, value*scale)
		if len(result.Benchmark) == len(result.Dates) {
			curve.Benchmark = append(curve.Benchmark, result.Benchmark[i]*benchmarkScale)
		}
	}
}

func appendTemperatureGap(curve *temperatureLabCurve) {
	if len(curve.Dates) == 0 || (len(curve.Breaks) > 0 && curve.Breaks[len(curve.Breaks)-1] == len(curve.Dates)) {
		return
	}
	curve.Breaks = append(curve.Breaks, len(curve.Dates))
}

func temperatureLabHasGap(previousEnd, nextStart string) bool {
	previous, previousErr := time.Parse(time.DateOnly, previousEnd)
	next, nextErr := time.Parse(time.DateOnly, nextStart)
	return previousErr == nil && nextErr == nil && next.Sub(previous) > 7*24*time.Hour
}

func findLayered(result backtest.Result) backtest.Strategy {
	for _, strategy := range result.Strategies {
		if strategy.Name == "layered" {
			return strategy
		}
	}
	return backtest.Strategy{}
}
func derefFloat(v *float64) float64 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return 0
	}
	return *v
}

func normalizeTemperatureGrid(g temperatureLabGrid, p engine.Params) temperatureLabGrid {
	if len(g.BaseCheap) == 0 {
		g.BaseCheap = []float64{p.Position.BaseCheap}
	}
	if len(g.BaseFair) == 0 {
		g.BaseFair = []float64{p.Position.BaseFair}
	}
	if len(g.BaseExpensive) == 0 {
		g.BaseExpensive = []float64{p.Position.BaseExpensive}
	}
	if len(g.Step) == 0 {
		g.Step = []float64{p.Position.Step}
	}
	if len(g.CheapBelow) == 0 {
		g.CheapBelow = []float64{p.CheapBelow}
	}
	if len(g.ExpensiveAbove) == 0 {
		g.ExpensiveAbove = []float64{p.ExpensiveAbove}
	}
	if len(g.EMASpan) == 0 {
		g.EMASpan = []int{p.EMASpan}
	}
	if len(g.Smoothing) == 0 {
		g.Smoothing = []string{"ema"}
	}
	return g
}
func gridSize(g temperatureLabGrid) int {
	return len(g.BaseCheap) * len(g.BaseFair) * len(g.BaseExpensive) * len(g.Step) * len(g.CheapBelow) * len(g.ExpensiveAbove) * len(g.EMASpan) * len(g.Smoothing)
}
func forEachTemperatureParams(g temperatureLabGrid, base engine.Params, fn func(engine.Params) bool) {
	for _, cheap := range g.BaseCheap {
		for _, fair := range g.BaseFair {
			for _, expensive := range g.BaseExpensive {
				for _, step := range g.Step {
					for _, low := range g.CheapBelow {
						for _, high := range g.ExpensiveAbove {
							for _, ema := range g.EMASpan {
								for _, smoothing := range g.Smoothing {
									p := base
									p.Position = engine.PositionParams{BaseCheap: cheap, BaseFair: fair, BaseExpensive: expensive, Step: step}
									p.CheapBelow, p.ExpensiveAbove, p.EMASpan = low, high, ema
									if strings.EqualFold(smoothing, "none") {
										p.EMASpan = 1
									}
									if !fn(p) {
										return
									}
								}
							}
						}
					}
				}
			}
		}
	}
}
