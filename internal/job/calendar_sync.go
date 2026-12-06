package job

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/szse"
	"market-thermometer/internal/store"
)

// CalendarMonthFetcher 拉取一个自然月的官方日历（szse.Client 实现）。
type CalendarMonthFetcher interface {
	Month(ctx context.Context, year, month int) ([]szse.Day, error)
}

// CalendarMonthResult 是单月同步结果。
type CalendarMonthResult struct {
	Month     string `json:"month"` // YYYY-MM
	Days      int    `json:"days"`
	OpenDays  int    `json:"openDays"`
	Changed   int    `json:"changed"`
	Published bool   `json:"published"`
	Error     string `json:"error,omitempty"`
}

// CalendarSyncer 把深交所官方交易日历安全增量写入 trade_calendar（P10-A1）：
// 拉取失败 / 校验不通过整月拒写，保留既有内置日历；未发布月份视为正常、不推断休市。
type CalendarSyncer struct {
	st      *store.Store
	fetch   CalendarMonthFetcher
	now     func() time.Time
	logf    func(string, ...any)
	every   time.Duration
	mu      sync.Mutex
	lastDay string
}

func NewCalendarSyncer(st *store.Store, fetch CalendarMonthFetcher) *CalendarSyncer {
	return &CalendarSyncer{st: st, fetch: fetch, now: time.Now, logf: log.Printf, every: time.Hour}
}

// SyncMonths 依次同步给定月份（time 只取年月）。任一月失败不影响其余月，返回首个硬错误。
func (c *CalendarSyncer) SyncMonths(ctx context.Context, months []time.Time) ([]CalendarMonthResult, error) {
	var firstErr error
	out := make([]CalendarMonthResult, 0, len(months))
	for _, m := range months {
		y, mo := m.Year(), int(m.Month())
		res := CalendarMonthResult{Month: fmt.Sprintf("%04d-%02d", y, mo)}
		days, err := c.fetch.Month(ctx, y, mo)
		switch {
		case errors.Is(err, szse.ErrNotPublished):
			// 未发布不是失败，也不推断休市
		case err != nil:
			res.Error = err.Error()
			if firstErr == nil {
				firstErr = err
			}
		default:
			res.Published = true
			res.Days = len(days)
			rows := make([]store.CalendarDay, len(days))
			for i, d := range days {
				rows[i] = store.CalendarDay{Date: d.Date, Open: d.Open}
				if d.Open {
					res.OpenDays++
				}
			}
			changed, err := c.st.ApplyOfficialCalendar(ctx, rows, store.CalendarSourceOfficial, c.now())
			if err != nil {
				res.Error = err.Error()
				if firstErr == nil {
					firstErr = err
				}
			}
			res.Changed = changed
		}
		out = append(out, res)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
	}
	return out, firstErr
}

// DefaultMonths 返回当月与下月（北京时间）。
func DefaultCalendarMonths(now time.Time) []time.Time {
	t := now.In(ds.Shanghai)
	cur := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, ds.Shanghai)
	return []time.Time{cur, cur.AddDate(0, 1, 0)}
}

// Run 每小时检查一次，北京时间每天最多同步一轮（当月 + 下月）；失败只记日志，下一天再试。
func (c *CalendarSyncer) Run(ctx context.Context) {
	t := time.NewTicker(c.every)
	defer t.Stop()
	for {
		c.runOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *CalendarSyncer) runOnce(ctx context.Context) {
	day := c.now().In(ds.Shanghai).Format(time.DateOnly)
	c.mu.Lock()
	if c.lastDay == day {
		c.mu.Unlock()
		return
	}
	c.lastDay = day
	c.mu.Unlock()
	results, err := c.SyncMonths(ctx, DefaultCalendarMonths(c.now()))
	if err != nil {
		c.logf("深交所交易日历同步失败（保留既有日历，明日再试）：%v", err)
		return
	}
	for _, r := range results {
		if r.Published && r.Changed > 0 {
			c.logf("深交所交易日历 %s 已同步：%d 天（交易日 %d），变更 %d 天", r.Month, r.Days, r.OpenDays, r.Changed)
		}
	}
}
