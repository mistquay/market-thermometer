package store

import (
	"context"
	"database/sql"
	"strings"

	ds "market-thermometer/internal/datasource"
)

func (s *Store) SaveKlines(ctx context.Context, symbol, interval, source string, ks []ds.Kline) error {
	if len(ks) == 0 {
		return nil
	}
	dedup := make([]ds.Kline, 0, len(ks))
	pos := make(map[int64]int, len(ks))
	for _, k := range ks {
		if idx, ok := pos[k.T]; ok {
			dedup[idx] = k
		} else {
			pos[k.T] = len(dedup)
			dedup = append(dedup, k)
		}
	}

	s.duckWriteMu.Lock()
	defer s.duckWriteMu.Unlock()

	tx, err := s.duck.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	const chunk = 400
	for i := 0; i < len(dedup); i += chunk {
		part := dedup[i:min(i+chunk, len(dedup))]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO crypto_bar(symbol,interval,t,open,high,low,close,volume,quote,source) VALUES `)
		args := make([]any, 0, len(part)*10)
		for j, k := range part {
			if j > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(`(?,?,?,?,?,?,?,?,?,?)`)
			args = append(args, symbol, interval, k.T, k.Open, k.High, k.Low, k.Close, k.Volume, k.Quote, source)
		}
		sb.WriteString(` ON CONFLICT(symbol,interval,t) DO UPDATE SET open=excluded.open, high=excluded.high, low=excluded.low, close=excluded.close,
			volume=excluded.volume, quote=excluded.quote, source=excluded.source`)
		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Klines(ctx context.Context, symbol, interval string, from, to int64) ([]ds.Kline, error) {
	if to == 0 {
		to = 1 << 62
	}
	rows, err := s.duck.QueryContext(ctx, `SELECT t, open, high, low, close, volume, quote FROM crypto_bar
		WHERE symbol=? AND interval=? AND t>=? AND t<? ORDER BY t`, symbol, interval, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ds.Kline{}
	for rows.Next() {
		var k ds.Kline
		if err := rows.Scan(&k.T, &k.Open, &k.High, &k.Low, &k.Close, &k.Volume, &k.Quote); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) KlinesBefore(ctx context.Context, symbol, interval string, to int64, limit int) ([]ds.Kline, error) {
	if to == 0 {
		to = 1 << 62
	}
	rows, err := s.duck.QueryContext(ctx, `SELECT t, open, high, low, close, volume, quote FROM crypto_bar
		WHERE symbol=? AND interval=? AND t<? ORDER BY t DESC LIMIT ?`, symbol, interval, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ds.Kline{}
	for rows.Next() {
		var k ds.Kline
		if err := rows.Scan(&k.T, &k.Open, &k.High, &k.Low, &k.Close, &k.Volume, &k.Quote); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func (s *Store) KlineLast(ctx context.Context, symbol, interval string) (int64, error) {
	var t sql.NullInt64
	err := s.duck.QueryRowContext(ctx, `SELECT MAX(t) FROM crypto_bar WHERE symbol=? AND interval=?`, symbol, interval).Scan(&t)
	return t.Int64, err
}

type KlineCoverage struct {
	Symbol   string `json:"symbol"`
	Interval string `json:"interval"`
	First    int64  `json:"first"`
	Last     int64  `json:"last"`
	Count    int    `json:"count"`
	Source   string `json:"source"`
}

func (s *Store) KlineCoverages(ctx context.Context) ([]KlineCoverage, error) {
	rows, err := s.duck.QueryContext(ctx, `SELECT symbol, interval, MIN(t), MAX(t), COUNT(*), MAX(source) FROM crypto_bar GROUP BY symbol, interval ORDER BY symbol, interval`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KlineCoverage{}
	for rows.Next() {
		var c KlineCoverage
		if err := rows.Scan(&c.Symbol, &c.Interval, &c.First, &c.Last, &c.Count, &c.Source); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
