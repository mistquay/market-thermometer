package web

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strings"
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
}

func (s *Server) temperatureLab(w http.ResponseWriter, r *http.Request) {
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
	days, _, err := job.LoadDays(ctx, s.store, s.hub, market.CN, active)
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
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
	results := make([]temperatureLabCandidate, 0, count)
	forEachTemperatureParams(grid, active, func(p engine.Params) bool {
		if ctx.Err() != nil {
			return false
		}
		if err := p.Validate(); err != nil {
			return true
		}
		_, events := engine.RunSignals(days, p.SignalRules())
		all := backtest.Run(days, events, cfg)
		outCfg := cfg
		outCfg.From = req.From
		outCfg.To = req.To
		if outCfg.From == "" {
			outCfg.From = cfg.From
		}
		allStrat := findLayered(all)
		out := allStrat
		if req.To != "" || req.From != "" {
			outCfg.From = req.From
			if outCfg.From == "" {
				outCfg.From = cfg.From
			}
			outCfg.To = req.To
			part := backtest.Run(days, events, outCfg)
			out = findLayered(part)
		}
		sharpe := derefFloat(out.Sharpe)
		train := allStrat
		trainReturn := train.TotalRet
		trainSharpe := derefFloat(train.Sharpe)
		stability := math.Abs(trainSharpe-sharpe) * 0.1
		results = append(results, temperatureLabCandidate{Params: p, Version: p.Version(), TrainSharpe: trainSharpe, TrainReturn: trainReturn, OutSharpe: sharpe, OutReturn: out.TotalRet, OutDrawdown: out.MaxDD, StabilityPenalty: stability, Score: sharpe - math.Abs(out.MaxDD) - stability})
		return true
	})
	if err := ctx.Err(); err != nil {
		writeErr(w, http.StatusRequestTimeout, "参数搜索已取消")
		return
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if len(results) > 100 {
		results = results[:100]
	}
	writeJSON(w, http.StatusOK, map[string]any{"activeVersion": active.Version(), "count": count, "candidates": results, "cancelable": true})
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
