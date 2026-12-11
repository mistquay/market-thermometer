package store

import (
	"context"
	"database/sql"
)

// PrevDayStockAmount 返回 before（YYYYMMDD 整数日期，不含）之前最近一个交易日沪深 A 股的全天成交额合计（元）与该日（YYYYMMDD）。
// 只算沪深 A 股（代码 60 / 68 / 00 / 30 开头），与首页全市场扫描的“沪深成交额”同口径：不含北交所、ETF 与 B 股。
// 给 v4 P8 首页市场带的“较上一交易日全天”兜底用（还没有上一交易日的分钟成交曲线时）。没有更早的日线时 day=0。
// 只读；SQL 只用两种分析库引擎都支持的语法（MAX、SUM、COALESCE、LIKE）。
func (s *Store) PrevDayStockAmount(ctx context.Context, before int) (total float64, day int, err error) {
	var d sql.NullInt64
	if err := s.duck.QueryRowContext(ctx, `SELECT MAX(d) FROM stock_daily_ext WHERE d<?`, before).Scan(&d); err != nil {
		return 0, 0, err
	}
	if !d.Valid || d.Int64 <= 0 {
		return 0, 0, nil
	}
	var sum sql.NullFloat64
	err = s.duck.QueryRowContext(ctx, `SELECT SUM(COALESCE(amount,0)) FROM stock_daily_ext WHERE d=?
		AND (code LIKE '60%' OR code LIKE '68%' OR code LIKE '00%' OR code LIKE '30%')`, d.Int64).Scan(&sum)
	if err != nil {
		return 0, 0, err
	}
	if !sum.Valid {
		return 0, int(d.Int64), nil
	}
	return sum.Float64, int(d.Int64), nil
}
