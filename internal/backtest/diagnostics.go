package backtest

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"time"
)

type DiagnosticsConfig struct {
	Axis        ScanAxis `json:"axis"`
	TrainMonths int      `json:"trainMonths"`
	TestMonths  int      `json:"testMonths"`
	StepMonths  int      `json:"stepMonths"`
	Runs        int      `json:"runs"`
	Seed        uint64   `json:"seed"`
}

type WalkWindow struct {
	TrainFrom string   `json:"trainFrom"`
	TrainTo   string   `json:"trainTo"`
	TestFrom  string   `json:"testFrom"`
	TestTo    string   `json:"testTo"`
	Selected  float64  `json:"selected"`
	TrainRet  float64  `json:"trainRet"`
	TestRet   float64  `json:"testRet"`
	BenchRet  float64  `json:"benchRet"`
	Excess    float64  `json:"excess"`
	WinRate   *float64 `json:"winRate"`
}

type WalkForwardResult struct {
	Windows   []WalkWindow `json:"windows"`
	Dates     []string     `json:"dates"`
	Equity    []float64    `json:"equity"`
	Benchmark []float64    `json:"benchmark"`
}

type WalkEvaluation struct {
	Dates     []string
	Equity    []float64
	Benchmark []float64
	Trades    []float64
}

type MonteCarloResult struct {
	Runs        int     `json:"runs"`
	Trades      int     `json:"trades"`
	Seed        uint64  `json:"seed"`
	P5          float64 `json:"p5"`
	P25         float64 `json:"p25"`
	P50         float64 `json:"p50"`
	P75         float64 `json:"p75"`
	P95         float64 `json:"p95"`
	DrawdownP95 float64 `json:"drawdownP95"`
	LossRate    float64 `json:"lossRate"`
}

type DiagnosticsResult struct {
	Walk       WalkForwardResult `json:"walk"`
	MonteCarlo *MonteCarloResult `json:"monteCarlo"`
	TradeCount int               `json:"tradeCount"`
}

type walkEvaluator func(from, to string, candidate float64) (WalkEvaluation, error)

func RunWalkForward(ctx context.Context, dates []string, config DiagnosticsConfig, evaluate walkEvaluator) (WalkForwardResult, error) {
	var out WalkForwardResult
	if err := validateScanValues(config.Axis.Values); err != nil {
		return out, err
	}
	if config.TrainMonths <= 0 || config.TestMonths <= 0 || config.StepMonths < config.TestMonths ||
		config.TrainMonths > 120 || config.TestMonths > 120 || config.StepMonths > 120 {
		return out, fmt.Errorf("训练、测试和步长须为 1–120 个月，步长至少等于测试窗口")
	}
	if len(dates) < 4 || !slices.IsSorted(dates) {
		return out, fmt.Errorf("走步检验缺少按日期排列的有效行情")
	}
	first, err := time.Parse(time.DateOnly, dates[0])
	if err != nil {
		return out, err
	}
	last, err := time.Parse(time.DateOnly, dates[len(dates)-1])
	if err != nil {
		return out, err
	}
	capital, benchmark := 1.0, 1.0
	for shift := 0; ; shift += config.StepMonths {
		if err := ctx.Err(); err != nil {
			return WalkForwardResult{}, err
		}
		start := first.AddDate(0, shift, 0)
		boundary := first.AddDate(0, shift+config.TrainMonths, 0)
		end := first.AddDate(0, shift+config.TrainMonths+config.TestMonths, 0)
		if boundary.After(last) {
			break
		}
		lo := sort.SearchStrings(dates, start.Format(time.DateOnly))
		mid := sort.SearchStrings(dates, boundary.Format(time.DateOnly))
		hi := sort.SearchStrings(dates, end.Format(time.DateOnly))
		if mid-lo < 2 || hi-mid < 2 {
			continue
		}
		window := WalkWindow{TrainFrom: dates[lo], TrainTo: dates[mid-1], TestFrom: dates[mid], TestTo: dates[hi-1], TrainRet: math.Inf(-1)}
		for _, candidate := range config.Axis.Values {
			sample, err := evaluateWalkWindow(ctx, evaluate, window.TrainFrom, window.TrainTo, candidate)
			if err != nil {
				return WalkForwardResult{}, err
			}
			if ret := sample.Equity[len(sample.Equity)-1] - 1; ret > window.TrainRet {
				window.TrainRet, window.Selected = ret, candidate
			}
		}
		sample, err := evaluateWalkWindow(ctx, evaluate, window.TestFrom, window.TestTo, window.Selected)
		if err != nil {
			return WalkForwardResult{}, err
		}
		window.TestRet = sample.Equity[len(sample.Equity)-1] - 1
		window.BenchRet = sample.Benchmark[len(sample.Benchmark)-1] - 1
		window.Excess = window.TestRet - window.BenchRet
		if len(sample.Trades) > 0 {
			wins := 0
			for _, ret := range sample.Trades {
				if ret > 0 {
					wins++
				}
			}
			window.WinRate = new(float64(wins) / float64(len(sample.Trades)))
		}
		for i, date := range sample.Dates {
			out.Dates = append(out.Dates, date)
			out.Equity = append(out.Equity, capital*sample.Equity[i])
			out.Benchmark = append(out.Benchmark, benchmark*sample.Benchmark[i])
		}
		capital = out.Equity[len(out.Equity)-1]
		benchmark = out.Benchmark[len(out.Benchmark)-1]
		out.Windows = append(out.Windows, window)
	}
	if len(out.Windows) == 0 {
		return out, fmt.Errorf("历史行情不足以组成训练窗和样本外测试窗")
	}
	return out, nil
}

func evaluateWalkWindow(ctx context.Context, evaluate walkEvaluator, from, to string, candidate float64) (WalkEvaluation, error) {
	if err := ctx.Err(); err != nil {
		return WalkEvaluation{}, err
	}
	sample, err := evaluate(from, to, candidate)
	if err != nil {
		return sample, err
	}
	n := len(sample.Dates)
	if n < 2 || len(sample.Equity) != n || len(sample.Benchmark) != n || !slices.IsSorted(sample.Dates) || sample.Dates[0] < from || sample.Dates[n-1] > to {
		return sample, fmt.Errorf("%s 至 %s 缺少有效且对齐的走步行情", from, to)
	}
	for i := range n {
		if !finiteDraftValue(sample.Equity[i]) || !finiteDraftValue(sample.Benchmark[i]) || sample.Equity[i] < 0 || sample.Benchmark[i] <= 0 {
			return sample, fmt.Errorf("走步回测产生无效净值")
		}
	}
	return sample, nil
}

func RunMonteCarlo(ctx context.Context, trades []float64, runs int, seed uint64) (MonteCarloResult, error) {
	var out MonteCarloResult
	if runs < 500 || runs > 1000 || len(trades) < 2 {
		return out, fmt.Errorf("蒙特卡洛需要 500–1000 次模拟与至少两笔已结束的交易")
	}
	for _, ret := range trades {
		if !finiteDraftValue(ret) || ret < -1 {
			return out, fmt.Errorf("交易收益序列存在无效值")
		}
	}
	random := rand.New(rand.NewPCG(seed, 1))
	terminal, drawdowns := make([]float64, runs), make([]float64, runs)
	losses := 0
	for i := range runs {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		equity, peak, maxDD := 1.0, 1.0, 0.0
		for range trades {
			equity *= 1 + trades[random.IntN(len(trades))]
			peak = max(peak, equity)
			maxDD = max(maxDD, 1-equity/peak)
		}
		if !finiteDraftValue(equity) {
			return out, fmt.Errorf("交易重抽样产生超出范围的净值")
		}
		terminal[i], drawdowns[i] = equity-1, maxDD
		if equity < 1 {
			losses++
		}
	}
	slices.Sort(terminal)
	slices.Sort(drawdowns)
	return MonteCarloResult{Runs: runs, Trades: len(trades), Seed: seed,
		P5: diagnosticQuantile(terminal, .05), P25: diagnosticQuantile(terminal, .25), P50: diagnosticQuantile(terminal, .5),
		P75: diagnosticQuantile(terminal, .75), P95: diagnosticQuantile(terminal, .95), DrawdownP95: diagnosticQuantile(drawdowns, .95),
		LossRate: float64(losses) / float64(runs)}, nil
}

func diagnosticQuantile(sorted []float64, p float64) float64 {
	index := float64(len(sorted)-1) * p
	lo, hi := int(math.Floor(index)), int(math.Ceil(index))
	return sorted[lo] + (sorted[hi]-sorted[lo])*(index-float64(lo))
}
