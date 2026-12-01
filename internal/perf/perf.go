// Package perf 统一按交易日收益计算年化表现和风险指标。
package perf

import (
	"math"
	"time"
)

const (
	CNPeriods       = 242
	CryptoPeriods   = 365
	DefaultRiskFree = 0.02
	RiskFreeBond    = "bond10y"
)

func ValidRiskFree(mode string) bool { return mode == "" || mode == "fixed" || mode == RiskFreeBond }

type Ratios struct {
	Sortino          *float64 `json:"sortino"`
	Calmar           *float64 `json:"calmar"`
	InformationRatio *float64 `json:"informationRatio"`
	Turnover         *float64 `json:"turnover"` // 区间内实际成交额占成交前净值的累计比例
}

type Summary struct {
	CAGR, Vol, MaxDD float64
	Sharpe           *float64
	Ratios
}

type BondYield struct {
	Date string
	Rate float64 // 年化小数
}

type Config struct {
	Periods    int
	Dates      []string
	BondYields []BondYield // 可选，按交易日期升序，使用上一个交易日已知值
	Turnover   []float64   // 各交易日的成交额 / 成交前净值
}

func Annualized(initial, last float64, intervals, periods int) float64 {
	if initial <= 0 || last <= 0 || intervals <= 0 {
		return 0
	}
	return math.Pow(last/initial, float64(periods)/float64(intervals)) - 1
}

func TradeFraction(notional, equity float64) float64 {
	if equity <= 0 {
		return 0
	}
	return math.Abs(notional) / equity
}

func Analyze(nav, benchmark []float64, cfg Config) Summary {
	var out Summary
	if len(nav) < 2 {
		return out
	}
	periods := cfg.Periods
	if periods <= 0 {
		periods = CNPeriods
	}
	annualizer := math.Sqrt(float64(periods))
	out.CAGR = Annualized(nav[0], nav[len(nav)-1], len(nav)-1, periods)
	peak := nav[0]
	var returns, excess, active moments
	var downside float64
	var rateIdx int
	for i := 1; i < len(nav); i++ {
		peak = max(peak, nav[i])
		if peak > 0 {
			out.MaxDD = min(out.MaxDD, nav[i]/peak-1)
		}
		if nav[i-1] <= 0 {
			continue
		}
		daily := nav[i]/nav[i-1] - 1
		free := bondAt(cfg, i-1, &rateIdx) / float64(periods)
		returns.add(daily)
		excess.add(daily - free)
		if daily < free {
			downside += (daily - free) * (daily - free)
		}
		if len(benchmark) == len(nav) && benchmark[i-1] > 0 && benchmark[i] > 0 {
			active.add(daily - (benchmark[i]/benchmark[i-1] - 1))
		}
	}
	out.Vol = returns.stdev() * annualizer
	if vol := excess.stdev(); vol > 1e-12 {
		out.Sharpe = new(excess.mean / vol * annualizer)
	}
	if downside > 0 && excess.n > 1 {
		out.Sortino = new(excess.mean / math.Sqrt(downside/float64(excess.n)) * annualizer)
	}
	if out.MaxDD < 0 {
		out.Calmar = new(out.CAGR / -out.MaxDD)
	}
	if tracking := active.stdev(); tracking > 1e-12 {
		out.InformationRatio = new(active.mean / tracking * annualizer)
	}
	if len(cfg.Turnover) == len(nav) {
		var turnover float64
		for _, value := range cfg.Turnover {
			turnover += value
		}
		out.Turnover = &turnover
	}
	return out
}

func bondAt(cfg Config, i int, index *int) float64 {
	if len(cfg.BondYields) == 0 || i >= len(cfg.Dates) {
		return DefaultRiskFree
	}
	date := cfg.Dates[i]
	for *index < len(cfg.BondYields) && cfg.BondYields[*index].Date <= date {
		(*index)++
	}
	if *index == 0 {
		return DefaultRiskFree
	}
	last := cfg.BondYields[*index-1]
	current, err := time.Parse(time.DateOnly, date)
	observed, obsErr := time.Parse(time.DateOnly, last.Date)
	if err != nil || obsErr != nil || current.Sub(observed) > 14*24*time.Hour {
		return DefaultRiskFree
	}
	return last.Rate
}

type moments struct {
	n             int
	mean, squared float64
}

func (m *moments) add(x float64) {
	m.n++
	delta := x - m.mean
	m.mean += delta / float64(m.n)
	m.squared += delta * (x - m.mean)
}

func (m moments) stdev() float64 {
	if m.n < 2 {
		return 0
	}
	return math.Sqrt(max(0, m.squared/float64(m.n-1)))
}
