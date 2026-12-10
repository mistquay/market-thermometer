package backtest

import (
	"fmt"
	"math"
	"slices"
	"time"

	"market-thermometer/internal/perf"
)

// ComboMember holds the net equity of an already simulated strategy in trading date order.
type ComboMember struct {
	Name   string    `json:"name"`
	Dates  []string  `json:"-"`
	Equity []float64 `json:"equity"`
	// BondYields 是子策略自己的无风险利率设置（选了十年国债时非空，否则按固定 2%），
	// 母组合重算子策略夏普时沿用，与单独回测时显示的夏普一致。
	BondYields []perf.BondYield `json:"-"`
}

type ComboPeriod struct {
	From    string  `json:"from"`
	To      string  `json:"to"`
	Split   string  `json:"split"`
	CostBps float64 `json:"costBps"` // 再平衡交易成本（基点，按双边成交额收取）；同时透传给温度计子策略，0 为不计
}

func (p *ComboPeriod) Validate() error {
	for _, date := range []string{p.From, p.To, p.Split} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return fmt.Errorf("母组合日期格式应为 YYYY-MM-DD")
			}
		}
	}
	if p.To != "" && p.From > p.To {
		return fmt.Errorf("起始日不得晚于结束日")
	}
	if math.IsNaN(p.CostBps) || p.CostBps < 0 || p.CostBps > 200 {
		return fmt.Errorf("母组合交易成本须在 0–200 基点之间")
	}
	if p.Split == "" {
		p.Split = DefaultConfig().Split
	}
	return nil
}

type ComboMetrics struct {
	TotalRet float64  `json:"totalRet"`
	CAGR     *float64 `json:"cagr"`
	Sharpe   *float64 `json:"sharpe"`
	MaxDD    float64  `json:"maxDD"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	perf.Ratios
}

type ComboComparison struct {
	SharpeMember    string   `json:"sharpeMember"`
	SharpeDelta     *float64 `json:"sharpeDelta"`
	DrawdownMember  string   `json:"drawdownMember"`
	DrawdownDelta   float64  `json:"drawdownDelta"`
	BenchmarkMember string   `json:"benchmarkMember"`
}

type ComboResult struct {
	Dates          []string        `json:"dates"`
	Equity         []float64       `json:"equity"`
	Drawdown       []float64       `json:"drawdown"`
	Members        []ComboMember   `json:"members"`
	InitialWeights []float64       `json:"initialWeights"`
	FinalWeights   []float64       `json:"finalWeights"`
	Rebalances     int             `json:"rebalances"`
	Correlation    [][]*float64    `json:"correlation"`
	Summary        ComboMetrics    `json:"summary"`
	InSample       *ComboMetrics   `json:"inSample,omitempty"`
	OutSample      *ComboMetrics   `json:"outSample,omitempty"`
	Split          string          `json:"split"`
	Yearly         []YearlyStat    `json:"yearly"`
	Comparison     ComboComparison `json:"comparison"`
	CostBps        float64         `json:"costBps"`
	TotalCost      float64         `json:"totalCost"`     // 再平衡累计交易成本（占初始净值）
	Contributions  []float64       `json:"contributions"` // 各子策略逐期加权收益贡献（占初始净值，不含成本）；合计 − TotalCost = 总收益
}

func RunStrategyCombo(members []ComboMember, weights []float64, rebalance string) (ComboResult, error) {
	return RunStrategyComboPeriod(members, weights, rebalance, ComboPeriod{})
}

// RunStrategyComboPeriod aligns exact common dates and uses closing weights for the next return.
func RunStrategyComboPeriod(members []ComboMember, weights []float64, rebalance string, period ComboPeriod) (ComboResult, error) {
	if err := period.Validate(); err != nil {
		return ComboResult{}, err
	}
	var inverse, quarterly bool
	switch rebalance {
	case "", "fixed", "fixed_monthly":
	case "fixed_quarterly":
		quarterly = true
	case "inverse_vol", "inverse_vol_monthly":
		inverse = true
	case "inverse_vol_quarterly":
		inverse, quarterly = true, true
	default:
		return ComboResult{}, fmt.Errorf("不支持的母组合配置方式或再平衡频率")
	}
	if len(members) < 2 || len(members) > 6 {
		return ComboResult{}, fmt.Errorf("请选择 2–6 条子策略")
	}
	target, err := comboWeights(weights, len(members))
	if err != nil {
		return ComboResult{}, err
	}
	dates, aligned, err := alignComboMembers(members, period)
	if err != nil {
		return ComboResult{}, err
	}
	days := len(dates)
	returns := make([][]float64, len(aligned))
	for k, member := range aligned {
		returns[k] = make([]float64, days-1)
		for i := 1; i < days; i++ {
			ratio := member.Equity[i] / member.Equity[i-1]
			if !comboPositive(ratio) {
				return ComboResult{}, fmt.Errorf("%s 的单日收益超出有效范围", member.Name)
			}
			returns[k][i-1] = ratio - 1
		}
	}
	out := ComboResult{Dates: dates, Members: aligned, InitialWeights: target, Split: period.Split,
		Equity: make([]float64, days), Drawdown: make([]float64, days), CostBps: period.CostBps, Contributions: make([]float64, len(aligned))}
	out.Equity[0] = 1
	current := slices.Clone(target)
	turnover := make([]float64, days)
	costRate := period.CostBps / 10000
	peak := 1.0
	for i := 1; i < days; i++ {
		var growth float64
		for k := range current {
			ratio := aligned[k].Equity[i] / aligned[k].Equity[i-1]
			// 精确归因：上一日收盘的金额权重 × 当日收益，逐日累加（初始净值为 1）
			out.Contributions[k] += out.Equity[i-1] * current[k] * (ratio - 1)
			current[k] *= ratio
			growth += current[k]
		}
		out.Equity[i] = out.Equity[i-1] * growth
		if !comboPositive(out.Equity[i]) {
			return ComboResult{}, fmt.Errorf("母组合净值超出有效范围")
		}
		for k := range current {
			current[k] /= growth
		}
		if comboBucket(dates[i-1], quarterly) != comboBucket(dates[i], quarterly) {
			out.Rebalances++
			previous := slices.Clone(current)
			copy(current, target)
			if inverse && i >= 20 {
				applyComboInverseVol(current, returns, i)
			}
			for k := range current {
				turnover[i] += math.Abs(current[k] - previous[k])
			}
			// 成本按扣费前市值 × 双边换手比例收取，按比例从各子策略中扣除，权重不变。
			if cost := out.Equity[i] * costRate * turnover[i]; cost > 0 {
				out.Equity[i] -= cost
				out.TotalCost += cost
			}
		}
		peak = max(peak, out.Equity[i])
		out.Drawdown[i] = out.Equity[i]/peak - 1
	}
	out.FinalWeights = current
	out.Summary = comboMetrics(dates, out.Equity, nil, turnover, nil)
	out.Correlation = comboCorrelations(returns)
	out.Comparison, out.Yearly = compareCombo(out.Summary, dates, out.Equity, aligned)
	benchmark := aligned[0].Equity
	for _, member := range aligned {
		if member.Name == out.Comparison.BenchmarkMember {
			benchmark = member.Equity
			break
		}
	}
	out.Summary.InformationRatio = perf.Analyze(out.Equity, benchmark, perf.Config{}).InformationRatio
	cut, _ := slices.BinarySearch(dates, period.Split)
	if cut >= 2 {
		out.InSample = new(comboMetrics(dates[:cut], out.Equity[:cut], benchmark[:cut], turnover[:cut], nil))
	}
	if days-cut >= 2 {
		out.OutSample = new(comboMetrics(dates[cut:], out.Equity[cut:], benchmark[cut:], turnover[cut:], nil))
	}

	return out, nil
}

func comboWeights(weights []float64, count int) ([]float64, error) {
	if len(weights) == 0 {
		out := make([]float64, count)
		for k := range out {
			out[k] = 1 / float64(count)
		}
		return out, nil
	}
	if len(weights) != count {
		return nil, fmt.Errorf("初始权重数量与子策略数量不一致")
	}
	for _, w := range weights {
		if w < 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			return nil, fmt.Errorf("初始权重必须为有限非负数")
		}
	}
	if slices.Max(weights) == 0 {
		return nil, fmt.Errorf("至少一条策略的初始权重须大于零")
	}
	out := slices.Clone(weights)
	normalizeComboWeights(out)
	return out, nil
}

func normalizeComboWeights(weights []float64) {
	maxWeight := slices.Max(weights)
	var sum float64
	for i := range weights {
		weights[i] /= maxWeight
		sum += weights[i]
	}
	for i := range weights {
		weights[i] /= sum
	}
}

func alignComboMembers(members []ComboMember, period ComboPeriod) ([]string, []ComboMember, error) {
	aligned := make([]ComboMember, len(members))
	for k, member := range members {
		if len(member.Dates) != len(member.Equity) || len(member.Dates) < 2 {
			return nil, nil, fmt.Errorf("%s 没有完整的子策略净值", member.Name)
		}
		for i, date := range member.Dates {
			if _, err := time.Parse(time.DateOnly, date); err != nil || (i > 0 && date <= member.Dates[i-1]) || !comboPositive(member.Equity[i]) {
				return nil, nil, fmt.Errorf("%s 的子策略净值或日期无效", member.Name)
			}
		}
		aligned[k].Name, aligned[k].BondYields = member.Name, member.BondYields
	}
	indices := make([]int, len(members))
	var dates []string
	for _, date := range members[0].Dates {
		if date < period.From || (period.To != "" && date > period.To) {
			continue
		}
		common := true
		for k, member := range members {
			i := indices[k]
			for i < len(member.Dates) && member.Dates[i] < date {
				i++
			}
			indices[k] = i
			if i == len(member.Dates) || member.Dates[i] != date {
				common = false
				break
			}
		}
		if common {
			dates = append(dates, date)
			for k, member := range members {
				aligned[k].Equity = append(aligned[k].Equity, member.Equity[indices[k]])
			}
		}
	}
	if len(dates) < 2 {
		return nil, nil, fmt.Errorf("子策略共同交易日不足两日")
	}
	for _, member := range aligned {
		base := member.Equity[0]
		for i := range member.Equity {
			member.Equity[i] /= base
			if !comboPositive(member.Equity[i]) {
				return nil, nil, fmt.Errorf("%s 的净值超出有效范围", member.Name)
			}
		}
	}
	return dates, aligned, nil
}

func comboBucket(date string, quarterly bool) string {
	if !quarterly {
		return date[:7]
	}
	month := (date[5]-'0')*10 + date[6] - '0'
	return date[:4] + string(rune('1'+(month-1)/3))
}

func comboPositive(x float64) bool { return x > 0 && !math.IsInf(x, 0) }

func applyComboInverseVol(weights []float64, returns [][]float64, end int) {
	for k := range weights {
		_, vol := comboMeanVol(returns[k][max(0, end-60):end])
		weights[k] = 1 / max(vol, 0.0001)
	}
	normalizeComboWeights(weights)
}

func comboMeanVol(series []float64) (float64, float64) {
	var mean, ss float64
	for i, x := range series {
		diff := x - mean
		mean += diff / float64(i+1)
		ss += diff * (x - mean)
	}
	if len(series) < 2 {
		return mean, 0
	}
	return mean, math.Sqrt(max(0, ss/float64(len(series)-1)))
}

// comboMetrics 计算净值指标；bonds 为空时无风险利率按固定 2%，否则按日期取十年国债收益率。
func comboMetrics(dates []string, equity, benchmark, turnover []float64, bonds []perf.BondYield) ComboMetrics {
	last := len(equity) - 1
	stats := perf.Analyze(equity, benchmark, perf.Config{Dates: dates, BondYields: bonds, Turnover: turnover})
	out := ComboMetrics{TotalRet: equity[last]/equity[0] - 1, MaxDD: stats.MaxDD, From: dates[0], To: dates[last], Ratios: stats.Ratios}
	if last >= 25 {
		out.CAGR = &stats.CAGR
	}
	if last >= 3 {
		out.Sharpe = stats.Sharpe
	}
	return out
}

func comboCorrelations(returns [][]float64) [][]*float64 {
	out := make([][]*float64, len(returns))
	for i := range out {
		out[i] = make([]*float64, len(returns))
		out[i][i] = new(1.0)
		for j := range i {
			value := pearson(returns[i], returns[j])
			if !math.IsNaN(value) {
				out[i][j] = new(max(-1, min(1, value)))
			}
			out[j][i] = out[i][j]
		}
	}
	return out
}

func compareCombo(summary ComboMetrics, dates []string, equity []float64, members []ComboMember) (ComboComparison, []YearlyStat) {
	var out ComboComparison
	bestSharpe, bestDD := math.Inf(-1), math.Inf(-1)
	var bestBonds []perf.BondYield
	benchmark := members[0].Equity
	out.BenchmarkMember = members[0].Name
	for _, member := range members {
		// 子策略夏普沿用其自己的无风险利率设置，与单独回测一致
		m := comboMetrics(dates, member.Equity, nil, nil, member.BondYields)
		if m.Sharpe != nil && *m.Sharpe > bestSharpe {
			bestSharpe, out.SharpeMember, benchmark, bestBonds = *m.Sharpe, member.Name, member.Equity, member.BondYields
			out.BenchmarkMember = member.Name
		}
		if m.MaxDD > bestDD {
			bestDD, out.DrawdownMember = m.MaxDD, member.Name
		}
	}
	// 夏普差按同一无风险利率口径比较：母组合在这里改用最佳子策略的利率设置重算
	comboSharpe := summary.Sharpe
	if len(bestBonds) > 0 {
		comboSharpe = comboMetrics(dates, equity, nil, nil, bestBonds).Sharpe
	}
	if comboSharpe != nil && !math.IsInf(bestSharpe, 0) {
		out.SharpeDelta = new(*comboSharpe - bestSharpe)
	}
	out.DrawdownDelta = summary.MaxDD - bestDD
	return out, yearlyStats(dates, equity, benchmark)
}
