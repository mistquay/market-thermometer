package store

import (
	"context"
	"math"
	"sort"
	"time"
)

// CorpActions 汇总个股的除权事件（stock_bar.mult ≠ 1 的交易日）与现金分红，
// 用于把历史每股现金分红折算到目标日的股本口径（P9-A1/P9-A2）。
//
// stock_bar.mult = 除权日前一日收盘 ÷ 除权参考价。对「10 送 r 派 c」：
// 参考价 = (prevClose - c) / (1 + r)，因此股本扩张倍数 1 + r = mult × (1 - c / prevClose)。
// 除权日之后至目标日的股本扩张倍数之积即为该笔分红的折算分母，避免送转后股息率翻倍。
type CorpActions struct {
	events map[string][]shareEvent
	cash   map[string][]exDividend
	sorted bool
}

type shareEvent struct {
	d         int
	mult      float64
	prevClose float64
}

type exDividend struct {
	ex   int
	cash float64
}

// shareChangeMin 以下的股本扩张视为噪声（纯现金分红的 mult 已按现金扣除，残差应≈1）。
const shareChangeMin = 1.01

func NewCorpActions() *CorpActions {
	return &CorpActions{events: map[string][]shareEvent{}, cash: map[string][]exDividend{}}
}

// AddBar 记录一根日线的除权乘数；mult≈1 的日子不保存。prevClose 为前一交易日不复权收盘价（未知传 0）。
func (c *CorpActions) AddBar(code, date string, mult, prevClose float64) {
	c.addBarInt(code, dateInt(date), mult, prevClose)
}

func (c *CorpActions) addBarInt(code string, d int, mult, prevClose float64) {
	if !(mult > 0) || math.IsInf(mult, 0) || math.Abs(mult-1) < 1e-9 {
		return
	}
	c.events[code] = append(c.events[code], shareEvent{d: d, mult: mult, prevClose: prevClose})
	c.sorted = false
}

// AddDividend 记录一笔每股现金分红（ex 为 YYYY-MM-DD 除权除息日）。
func (c *CorpActions) AddDividend(code, exDate string, cash float64) {
	if !(cash > 0) || math.IsInf(cash, 0) {
		return
	}
	c.cash[code] = append(c.cash[code], exDividend{ex: dateInt(exDate), cash: cash})
	c.sorted = false
}

func (c *CorpActions) ensureSorted() {
	if c.sorted {
		return
	}
	for _, list := range c.events {
		sort.Slice(list, func(i, j int) bool { return list[i].d < list[j].d })
	}
	for _, list := range c.cash {
		sort.Slice(list, func(i, j int) bool { return list[i].ex < list[j].ex })
	}
	c.sorted = true
}

// shareFactor 返回某个除权日的股本扩张倍数（扣除当日现金分红对 mult 的影响）。
func (c *CorpActions) shareFactor(code string, ev shareEvent) float64 {
	cashOn := 0.0
	for _, div := range c.cash[code] {
		if div.ex == ev.d {
			cashOn += div.cash
		}
	}
	f := ev.mult
	if cashOn > 0 && ev.prevClose > cashOn {
		f = ev.mult * (1 - cashOn/ev.prevClose)
	}
	if f < shareChangeMin {
		return 1
	}
	return f
}

// CashTTM 返回 (date-1年, date] 内按目标日股本口径折算后的每股现金分红合计。
func (c *CorpActions) CashTTM(code, date string) float64 {
	at, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return 0
	}
	c.ensureSorted()
	target := dateInt(date)
	start := dateInt(at.AddDate(-1, 0, 0).Format(time.DateOnly))
	total := 0.0
	events := c.events[code]
	for _, div := range c.cash[code] {
		if div.ex <= start || div.ex > target {
			continue
		}
		factor := 1.0
		for _, ev := range events {
			if ev.d >= div.ex && ev.d <= target {
				factor *= c.shareFactor(code, ev)
			}
		}
		total += div.cash / factor
	}
	return total
}

// loadCorpActions 读取 [fromD, toD] 区间的除权事件与现金分红（仅 mult≠1 的交易日）。
func (s *Store) loadCorpActions(ctx context.Context, fromD, toD int) (*CorpActions, error) {
	out := NewCorpActions()
	lookbackD := fromD
	if t, err := time.Parse(time.DateOnly, intDate(fromD)); err == nil {
		lookbackD = dateInt(t.AddDate(0, 0, -30).Format(time.DateOnly))
	}
	rows, err := s.duck.QueryContext(ctx, `SELECT code, d, mult, COALESCE(prev_close, 0) FROM (
		SELECT code, d, mult, LAG(close) OVER (PARTITION BY code ORDER BY d) AS prev_close
		FROM stock_bar WHERE d >= ? AND d <= ?
	) q WHERE mult > 0 AND ABS(mult - 1) > 1e-9`, lookbackD, toD)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var code string
		var d int
		var mult, prev float64
		if err := rows.Scan(&code, &d, &mult, &prev); err != nil {
			rows.Close()
			return nil, err
		}
		if d >= fromD {
			out.addBarInt(code, d, mult, prev)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	divs, err := s.duck.QueryContext(ctx, `SELECT code, ex_date, cash_per_share FROM stock_cash_dividend WHERE ex_date >= ? AND ex_date <= ?`, intDate(fromD), intDate(toD))
	if err != nil {
		return nil, err
	}
	defer divs.Close()
	for divs.Next() {
		var code, ex string
		var cash float64
		if err := divs.Scan(&code, &ex, &cash); err != nil {
			return nil, err
		}
		out.AddDividend(code, ex, cash)
	}
	return out, divs.Err()
}
