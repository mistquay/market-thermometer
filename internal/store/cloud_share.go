package store

import "context"

// RecentAmountTotals 返回 before（YYYYMMDD 整数日期，不含）之前最近 days 个交易日里每只股票的成交额合计（元），
// 以及这段窗口的起止日期（YYYYMMDD）。给 v4 P6 云图一句话算“一级行业近 20 个交易日的平均成交占比”用：
// 占比 = 行业成交额合计 ÷ 全市场成交额合计。只读；两条 SQL 都只用两种分析库引擎都支持的语法（DISTINCT、ORDER BY、LIMIT、GROUP BY）。
func (s *Store) RecentAmountTotals(ctx context.Context, before, days int) (totals map[string]float64, from, to int, err error) {
	totals = map[string]float64{}
	if days <= 0 {
		return totals, 0, 0, nil
	}
	rows, err := s.duck.QueryContext(ctx, `SELECT DISTINCT d FROM stock_daily_ext WHERE d<? ORDER BY d DESC LIMIT ?`, before, days)
	if err != nil {
		return nil, 0, 0, err
	}
	for rows.Next() {
		var d int
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return nil, 0, 0, err
		}
		if to == 0 || d > to {
			to = d
		}
		if from == 0 || d < from {
			from = d
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil || from == 0 {
		return totals, from, to, err
	}
	rows, err = s.duck.QueryContext(ctx, `SELECT code, SUM(COALESCE(amount,0)) FROM stock_daily_ext WHERE d>=? AND d<=? GROUP BY code`, from, to)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var sum float64
		if err := rows.Scan(&code, &sum); err != nil {
			return nil, 0, 0, err
		}
		if sum > 0 {
			totals[code] = sum
		}
	}
	return totals, from, to, rows.Err()
}
