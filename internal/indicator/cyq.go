package indicator

// 筹码分布 CYQ（P10-A3，纯本地计算、零外部请求）。
//
// 算法移植自 simonlin1212/a-stock-data (Apache-2.0) SKILL.md §4.6「筹码分布 CYQ」：
//   - 价格网格：[最低价 − pad, 最高价 + pad] 均分 grid 个点，pad = 区间 × 2%（区间为 0 时取价格的 2%，至少 0.01）；
//   - 当日筹码按三角分布撒在 [low, high]，峰值在均价 (high+low+close)/3，面积归一；
//     一字板全部堆在一个价位；振幅窄于网格步长、没有网格点落入区间时映射到最近网格点（避免丢失该日换手衰减）；
//   - 首日分布 = 期初全部流通筹码（不能从全零起步）；其后 chips = chips×(1−t) + 当日×t，t = 换手率×decay 夹到 [0,1]；
//   - 指标：获利比例（网格价 ≤ 现价的筹码占比）、平均成本、5/95 与 15/85 分位成本区间、集中度 (高−低)/(高+低)、筹码峰价位。
// 输入必须是前复权价（跨除权日用不复权价会算错成本）。这是推演不是实测持仓，看形态与相对变化。

import (
	"errors"
	"math"
	"sort"
)

// CYQBar 是一根前复权日线与当日换手率（百分数，0.31 表示 0.31%）。
type CYQBar struct {
	Date        string
	High        float64
	Low         float64
	Close       float64
	TurnoverPct float64
}

// CYQOptions 控制网格与衰减；零值使用默认（网格 300、衰减 1.0、直方图 60 桶）。
type CYQOptions struct {
	GridSize int
	Decay    float64
	Buckets  int
}

// CYQBucket 是下采样后的分布桶（价位为桶内加权中心）。
type CYQBucket struct {
	Price  float64 `json:"price"`
	Weight float64 `json:"weight"`
}

// CYQResult 是筹码分布指标。
type CYQResult struct {
	AsOf            string      `json:"asOf"`
	Days            int         `json:"days"`
	WindowTurnover  float64     `json:"windowTurnover"` // 窗口累计换手（百分数）
	Price           float64     `json:"price"`
	ProfitRatio     float64     `json:"profitRatio"`
	AvgCost         float64     `json:"avgCost"`
	Cost90Low       float64     `json:"cost90Low"`
	Cost90High      float64     `json:"cost90High"`
	Cost70Low       float64     `json:"cost70Low"`
	Cost70High      float64     `json:"cost70High"`
	Concentration90 float64     `json:"concentration90"`
	Concentration70 float64     `json:"concentration70"`
	PeakPrice       float64     `json:"peakPrice"`
	Buckets         []CYQBucket `json:"buckets"`
}

// triangularWeights 返回当日筹码在网格上的三角分布权重（面积归一）。
func triangularWeights(grid []float64, low, high, avg float64) []float64 {
	w := make([]float64, len(grid))
	if !valid(low) || !valid(high) || !valid(avg) || high < low {
		return w
	}
	nearest := func(x float64) int {
		best, bi := math.Inf(1), 0
		for i, g := range grid {
			if d := math.Abs(g - x); d < best {
				best, bi = d, i
			}
		}
		return bi
	}
	if high-low < 1e-9 { // 一字板
		w[nearest(low)] = 1
		return w
	}
	avg = math.Min(math.Max(avg, low), high)
	total := 0.0
	for i, g := range grid {
		switch {
		case g >= low && g <= avg:
			if avg-low > 1e-9 {
				w[i] = (g - low) / (avg - low)
			} else {
				w[i] = 1
			}
		case g > avg && g <= high:
			if high-avg > 1e-9 {
				w[i] = (high - g) / (high - avg)
			} else {
				w[i] = 1
			}
		}
		total += w[i]
	}
	if total > 0 {
		for i := range w {
			w[i] /= total
		}
		return w
	}
	w[nearest(avg)] = 1 // 振幅窄于网格步长的兜底
	return w
}

// CYQ 计算筹码分布。bars 会按日期升序处理；无效行（高低收非正、换手缺失）被跳过。
func CYQ(bars []CYQBar, opt CYQOptions) (CYQResult, error) {
	if opt.GridSize <= 1 {
		opt.GridSize = 300
	}
	if opt.Decay <= 0 {
		opt.Decay = 1
	}
	if opt.Buckets <= 0 {
		opt.Buckets = 60
	}
	rows := make([]CYQBar, 0, len(bars))
	for _, b := range bars {
		if valid(b.High) && valid(b.Low) && valid(b.Close) && valid(b.TurnoverPct) && b.High > 0 && b.Low > 0 && b.Close > 0 {
			rows = append(rows, b)
		}
	}
	if len(rows) == 0 {
		return CYQResult{}, errors.New("cyq: 有效行数为 0（全部停牌或缺少换手率）")
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Date < rows[j].Date })
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, r := range rows {
		lo, hi = math.Min(lo, r.Low), math.Max(hi, r.High)
	}
	pad := (hi - lo) * 0.02
	if pad == 0 {
		pad = math.Max(lo*0.02, 0.01)
	}
	n := opt.GridSize
	grid := make([]float64, n)
	start, end := lo-pad, hi+pad
	for i := range grid {
		grid[i] = start + (end-start)*float64(i)/float64(n-1)
	}
	var chips []float64
	cumTurn := 0.0
	for _, r := range rows {
		t := math.Min(math.Max(r.TurnoverPct/100*opt.Decay, 0), 1)
		w := triangularWeights(grid, r.Low, r.High, (r.High+r.Low+r.Close)/3)
		if sum(w) <= 0 {
			continue
		}
		if chips == nil {
			chips = w
			continue
		}
		cumTurn += r.TurnoverPct
		for i := range chips {
			chips[i] = chips[i]*(1-t) + w[i]*t
		}
	}
	if chips == nil {
		return CYQResult{}, errors.New("cyq: 所有交易日的价格区间都无效")
	}
	total := sum(chips)
	if total <= 0 {
		return CYQResult{}, errors.New("cyq: 筹码总量为 0")
	}
	for i := range chips {
		chips[i] /= total
	}
	last := rows[len(rows)-1]
	price := last.Close
	cum := make([]float64, n)
	acc := 0.0
	for i, c := range chips {
		acc += c
		cum[i] = acc
	}
	priceAt := func(q float64) float64 { // np.interp(q, cum, grid)
		if q <= cum[0] {
			return grid[0]
		}
		for i := 1; i < n; i++ {
			if cum[i] >= q {
				if cum[i] == cum[i-1] {
					return grid[i]
				}
				return grid[i-1] + (q-cum[i-1])/(cum[i]-cum[i-1])*(grid[i]-grid[i-1])
			}
		}
		return grid[n-1]
	}
	res := CYQResult{AsOf: last.Date, Days: len(rows), WindowTurnover: cumTurn, Price: price}
	peak := 0
	for i, c := range chips {
		if grid[i] <= price {
			res.ProfitRatio += c
		}
		res.AvgCost += grid[i] * c
		if c > chips[peak] {
			peak = i
		}
	}
	res.PeakPrice = grid[peak]
	res.Cost90Low, res.Cost90High = priceAt(0.05), priceAt(0.95)
	res.Cost70Low, res.Cost70High = priceAt(0.15), priceAt(0.85)
	if s := res.Cost90High + res.Cost90Low; s != 0 {
		res.Concentration90 = (res.Cost90High - res.Cost90Low) / s
	}
	if s := res.Cost70High + res.Cost70Low; s != 0 {
		res.Concentration70 = (res.Cost70High - res.Cost70Low) / s
	}
	res.Buckets = downsample(grid, chips, opt.Buckets)
	return res, nil
}

func sum(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s
}

// downsample 把网格合并为至多 buckets 个桶（价位取桶内加权中心，空桶跳过）。
func downsample(grid, chips []float64, buckets int) []CYQBucket {
	n := len(grid)
	if buckets > n {
		buckets = n
	}
	out := make([]CYQBucket, 0, buckets)
	for b := 0; b < buckets; b++ {
		from, to := b*n/buckets, (b+1)*n/buckets
		w, px := 0.0, 0.0
		for i := from; i < to; i++ {
			w += chips[i]
			px += grid[i] * chips[i]
		}
		if w > 1e-9 {
			out = append(out, CYQBucket{Price: px / w, Weight: w})
		}
	}
	return out
}
