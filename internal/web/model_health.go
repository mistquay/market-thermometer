package web

import (
	"net/http"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
)

type modelHealthPeriod struct {
	Key             string  `json:"key"`
	Label           string  `json:"label"`
	From            string  `json:"from"`
	To              string  `json:"to"`
	Thermometer     float64 `json:"thermometer"`
	Valuation       float64 `json:"valuation"`
	Hold            float64 `json:"hold"`
	MA200           float64 `json:"ma200"`
	ExcessValuation float64 `json:"excessValuation"`
	ExcessHold      float64 `json:"excessHold"`
	ExcessMA200     float64 `json:"excessMA200"`
	MaxDDDiff       float64 `json:"maxDDDiff"`
	SharpeDiff      float64 `json:"sharpeDiff"`
}

type modelHealthResponse struct {
	Status      string              `json:"status"`
	Message     string              `json:"message"`
	GeneratedAt string              `json:"generatedAt"`
	Periods     []modelHealthPeriod `json:"periods"`
}

func (s *Server) modelHealth(w http.ResponseWriter, r *http.Request) {
	s.modelHealthMu.Lock()
	defer s.modelHealthMu.Unlock()
	if !s.modelHealthCacheAt.IsZero() && s.now().Sub(s.modelHealthCacheAt) < 24*time.Hour {
		writeJSON(w, http.StatusOK, s.modelHealthCache)
		return
	}
	p, err := s.store.ActiveParams(r.Context(), s.now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取生效参数失败")
		return
	}
	days, _, err := job.LoadDays(r.Context(), s.store, s.hub, market.CN, p)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取模型回测数据失败")
		return
	}
	if len(days) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "模型暂无可用回测数据")
		return
	}
	end := days[len(days)-1].Date
	cfg := backtest.DefaultConfig()
	cfg.From = days[0].Date
	cfg.To = end
	cfg.CostBps = 5
	cfg.ExecLag = 1
	cfg.Position = p.Position
	events := func() []engine.Event { _, events := engine.RunSignals(days, p.SignalRules()); return events }()
	periods := []struct{ key, label, from string }{
		{"1y", "最近 1 年", cutoffDate(end, 1)}, {"3y", "最近 3 年", cutoffDate(end, 3)}, {"5y", "最近 5 年", cutoffDate(end, 5)}, {"all", "全样本", days[0].Date}, {"out", "样本外", cfg.Split},
	}
	result := modelHealthResponse{GeneratedAt: s.now().Format(time.RFC3339), Periods: make([]modelHealthPeriod, 0, len(periods))}
	for _, period := range periods {
		if period.from == "" || period.from > end {
			continue
		}
		local := cfg
		local.From = period.from
		run := backtest.Run(days, events, local)
		row, ok := healthPeriod(period.key, period.label, run)
		if ok {
			result.Periods = append(result.Periods, row)
		}
	}
	result.Status, result.Message = healthStatus(result.Periods)
	s.modelHealthCache, s.modelHealthCacheAt = result, s.now()
	writeJSON(w, http.StatusOK, result)
}

func cutoffDate(end string, years int) string {
	d, err := time.Parse(time.DateOnly, end)
	if err != nil {
		return end
	}
	return d.AddDate(-years, 0, 0).Format(time.DateOnly)
}

func healthPeriod(key, label string, result backtest.Result) (modelHealthPeriod, bool) {
	row := modelHealthPeriod{Key: key, Label: label, From: result.From, To: result.To}
	thermoDD, thermoSharpe := 0.0, 0.0
	for _, strategy := range result.Strategies {
		switch strategy.Name {
		case "thermometer":
			row.Thermometer, thermoDD, thermoSharpe = strategy.TotalRet, strategy.MaxDD, valueOrZero(strategy.Sharpe)
		case "valuation":
			row.Valuation = strategy.TotalRet
			row.ExcessValuation = row.Thermometer - strategy.TotalRet
			row.MaxDDDiff = thermoDD - strategy.MaxDD
		case "hold":
			row.Hold = strategy.TotalRet
			row.ExcessHold = row.Thermometer - strategy.TotalRet
		case "ma200":
			row.MA200 = strategy.TotalRet
			row.ExcessMA200 = row.Thermometer - strategy.TotalRet
		}
	}
	row.SharpeDiff = thermoSharpe
	return row, row.To != ""
}

func valueOrZero(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func healthStatus(periods []modelHealthPeriod) (string, string) {
	var recent, out *modelHealthPeriod
	for i := range periods {
		if periods[i].Key == "3y" {
			recent = &periods[i]
		}
		if periods[i].Key == "out" {
			out = &periods[i]
		}
	}
	if recent != nil && out != nil && recent.ExcessValuation < 0 && out.ExcessValuation < 0 {
		return "red", "当前参数近 3 年和样本外未跑赢估值基线"
	}
	if recent != nil && recent.ExcessValuation < 0 {
		return "yellow", "当前参数近 3 年未跑赢估值基线"
	}
	return "green", "当前参数未发现相对估值基线的近期劣势"
}
