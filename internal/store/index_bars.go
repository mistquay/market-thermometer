package store

import (
	"context"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

func (s *Store) UpsertIndexBars(ctx context.Context, code, source string, bars []ds.IndexDailyBar, updatedAt time.Time) error {
	valid := make(map[string]float64, len(bars))
	for _, bar := range bars {
		if _, err := time.Parse(time.DateOnly, bar.Date); err == nil && bar.Close > 0 {
			valid[bar.Date] = bar.Close
		}
	}
	if len(valid) == 0 {
		return nil
	}
	s.duckWriteMu.Lock()
	defer s.duckWriteMu.Unlock()
	tx, err := s.duck.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const chunk = 400
	parts := make([]string, 0, chunk)
	args := make([]any, 0, chunk*5)
	updated := ts(updatedAt)
	flush := func() error {
		if len(parts) == 0 {
			return nil
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO index_bar(code,date,close,source,updated_at) VALUES `+strings.Join(parts, ",")+
			` ON CONFLICT(code,date) DO UPDATE SET close=excluded.close, source=excluded.source, updated_at=excluded.updated_at`, args...)
		parts, args = parts[:0], args[:0]
		return err
	}
	for date, close := range valid {
		parts = append(parts, "(?,?,?,?,?)")
		args = append(args, code, date, close, source, updated)
		if len(parts) == chunk {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := flush(); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) IndexBars(ctx context.Context, code, from, to string) ([]ds.IndexDailyBar, string, error) {
	rows, err := s.duck.QueryContext(ctx, `SELECT date, close, source FROM index_bar WHERE code=? AND date BETWEEN ? AND ? ORDER BY date`, code, from, to)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var bars []ds.IndexDailyBar
	var source string
	for rows.Next() {
		var bar ds.IndexDailyBar
		if err := rows.Scan(&bar.Date, &bar.Close, &source); err != nil {
			return nil, "", err
		}
		bars = append(bars, bar)
	}
	return bars, source, rows.Err()
}
