package store

import (
	"context"
	"strings"
)

type PMBookWindow struct {
	Token string
	From  int64
	End   int64
}

// PMTwoSidedBookPresence 按输入顺序检查每个代币在 [From, End) 内是否有双边盘口。
func (s *Store) PMTwoSidedBookPresence(ctx context.Context, windows []PMBookWindow) ([]bool, error) {
	present := make([]bool, len(windows))
	const batchSize = 200
	for first := 0; first < len(windows); first += batchSize {
		batch := windows[first:min(first+batchSize, len(windows))]
		args := make([]any, 0, len(batch)*4)
		for i, window := range batch {
			args = append(args, first+i, window.Token, window.From, window.End)
		}
		values := strings.Repeat("(?,?,?,?),", len(batch)-1) + "(?,?,?,?)"
		rows, err := s.tick.QueryContext(ctx, `WITH intervals(i, token, from_t, end_t) AS (VALUES `+values+`)
			SELECT DISTINCT w.i FROM intervals w JOIN pm_book_token k ON k.token=w.token
			JOIN pm_book b ON b.k=k.id AND b.t>=w.from_t AND b.t<w.end_t
			WHERE b.bids<>'' AND b.asks<>''`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var i int
			if err := rows.Scan(&i); err != nil {
				rows.Close()
				return nil, err
			}
			present[i] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return present, nil
}
