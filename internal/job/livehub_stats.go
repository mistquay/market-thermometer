package job

import (
	"sync"
	"time"
)

// quoteStatsWindow：实时行情源健康按最近 10 分钟统计（方案 14.2：行情源最近 10 分钟成功率 ≥95%）。
const quoteStatsWindow = 10 * time.Minute

// QuoteStats 是 A 股实时行情批量请求在最近 10 分钟的统计（数据健康中心“实时行情源”数据域）。
type QuoteStats struct {
	Samples   int       `json:"samples"`
	Successes int       `json:"successes"`
	LastMs    int64     `json:"lastMs"`
	LastAt    time.Time `json:"lastAt"`
	LastErr   string    `json:"lastErr,omitempty"`
	LastErrAt time.Time `json:"lastErrAt"`
}

type quoteSample struct {
	at time.Time
	ok bool
}

// quoteStatsRing 记录每次批量报价请求的结果；只保留窗口内的样本。
type quoteStatsRing struct {
	mu        sync.Mutex
	samples   []quoteSample
	lastMs    int64
	lastAt    time.Time
	lastErr   string
	lastErrAt time.Time
}

func (q *quoteStatsRing) record(now time.Time, elapsed time.Duration, err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.trim(now)
	q.samples = append(q.samples, quoteSample{at: now, ok: err == nil})
	q.lastMs, q.lastAt = elapsed.Milliseconds(), now
	if err != nil {
		q.lastErr, q.lastErrAt = err.Error(), now
	}
}

func (q *quoteStatsRing) trim(now time.Time) {
	cut := 0
	for cut < len(q.samples) && now.Sub(q.samples[cut].at) > quoteStatsWindow {
		cut++
	}
	q.samples = q.samples[cut:]
}

func (q *quoteStatsRing) snapshot(now time.Time) QuoteStats {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.trim(now)
	out := QuoteStats{Samples: len(q.samples), LastMs: q.lastMs, LastAt: q.lastAt}
	for _, s := range q.samples {
		if s.ok {
			out.Successes++
		}
	}
	if now.Sub(q.lastErrAt) <= quoteStatsWindow {
		out.LastErr, out.LastErrAt = q.lastErr, q.lastErrAt
	}
	return out
}

// QuoteStats 返回 A 股实时行情最近 10 分钟的请求统计。
func (h *LiveQuoteHub) QuoteStats() QuoteStats {
	h.mu.Lock()
	e := h.engine
	h.mu.Unlock()
	if e != nil {
		return engineStats(e.Stats())
	}
	return h.quoteStats.snapshot(time.Now())
}

// HasStockBatch 表示 A 股实时行情走批量报价（腾讯批量快照）。
func (h *LiveQuoteHub) HasStockBatch() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stockBatch != nil || h.engine != nil
}
