package indicator

import "math"

// ATR 用首 n 根真实波幅的均值初始化，再按 Wilder 公式平滑。
func ATR(high, low, close []float64, n int) []float64 {
	out := make([]float64, len(close))
	var previous, sum float64
	var seen int
	for i := range out {
		out[i] = math.NaN()
		if n <= 0 || i >= len(high) || i >= len(low) {
			continue
		}
		tr := high[i] - low[i]
		if i > 0 {
			tr = max(tr, math.Abs(high[i]-close[i-1]), math.Abs(low[i]-close[i-1]))
		}
		if math.IsNaN(tr) || math.IsInf(tr, 0) || tr < 0 {
			seen, sum = 0, 0
			continue
		}
		if seen < n {
			seen++
			sum += tr
			if seen < n {
				continue
			}
			previous = sum / float64(n)
		} else {
			previous += (tr - previous) / float64(n)
		}
		out[i] = previous
	}
	return out
}
