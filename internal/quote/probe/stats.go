// Package probe 是 V9a 交易时段实时链路实测（mt probe realtime）：只读地测量通达信与腾讯批量报价、
// 分时、逐笔、排序行情列表、MAC 异动与板块行情的耗时、批量上限、返回顺序与字段，以及快照新鲜度。
// 不打开任何数据库、不写库、不记录源健康；结果以 JSON 报告输出，作为 V9b 行情引擎选源与定频的依据。
package probe

import (
	"math"
	"sort"
	"time"
)

// Summary 是一组样本（毫秒）的分布摘要。P95 用最近秩法（ceil(0.95·n) 位），样本少时等于最大值。
type Summary struct {
	N    int     `json:"n"`
	Min  float64 `json:"min"`
	P50  float64 `json:"p50"`
	P95  float64 `json:"p95"`
	Max  float64 `json:"max"`
	Mean float64 `json:"mean"`
}

// Summarize 计算分布摘要；空样本返回零值（N=0）。
func Summarize(xs []float64) Summary {
	if len(xs) == 0 {
		return Summary{}
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	sum := 0.0
	for _, x := range s {
		sum += x
	}
	return Summary{
		N:    len(s),
		Min:  round1(s[0]),
		P50:  round1(rank(s, 50)),
		P95:  round1(rank(s, 95)),
		Max:  round1(s[len(s)-1]),
		Mean: round1(sum / float64(len(s))),
	}
}

// rank 返回已排序样本的第 p 百分位（最近秩法）。
func rank(sorted []float64, p float64) float64 {
	i := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(sorted) {
		i = len(sorted) - 1
	}
	return sorted[i]
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

// ms 把时长换成毫秒（保留一位小数）。
func ms(d time.Duration) float64 { return round1(float64(d) / float64(time.Millisecond)) }
