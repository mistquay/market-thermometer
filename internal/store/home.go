package store

import (
	"context"
	"strings"
)

// RecentStockAmounts 返回一组证券在 after（YYYY-MM-DD，不含）之后的每日成交额（元，按日期升序），
// 供首页“我的今天”判断放量。只用两种分析库引擎都支持的语法。
func (s *Store) RecentStockAmounts(ctx context.Context, codes []string, after string) (map[string][]float64, error) {
	out := map[string][]float64{}
	if len(codes) == 0 {
		return out, nil
	}
	for start := 0; start < len(codes); start += nameQueryChunk {
		chunk := codes[start:min(start+nameQueryChunk, len(codes))]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, dateInt(after))
		for _, c := range chunk {
			args = append(args, c)
		}
		rows, err := s.duck.QueryContext(ctx, `SELECT code, d, COALESCE(amount,0) FROM stock_daily_ext
			WHERE d>? AND code IN (`+strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")+`) ORDER BY code, d`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var code string
			var d int
			var amount float64
			if err := rows.Scan(&code, &d, &amount); err != nil {
				rows.Close()
				return nil, err
			}
			out[code] = append(out[code], amount)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
