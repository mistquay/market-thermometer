package store

import (
	"context"
	"time"
)

// StockWatch 是本地统一自选记录（涵盖股票 stock、场内基金 fund、场外公募基金 ofund）。
type StockWatch struct {
	Kind    string `json:"kind"` // stock | fund | ofund
	Code    string `json:"code"`
	Name    string `json:"name,omitempty"`
	AddedAt string `json:"addedAt"`
}

func (s *Store) migrateStockWatch() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS stock_watch (
		kind     TEXT NOT NULL,
		code     TEXT NOT NULL,
		added_at TEXT NOT NULL,
		PRIMARY KEY (kind, code)
	)`); err != nil {
		return err
	}
	// v4 P18：资讯“与我相关”按代码查自选（newsMineSQL），主键以 kind 打头用不上，补一个按代码的索引。
	if _, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS stock_watch_code ON stock_watch(code)`); err != nil {
		return err
	}
	// 自动把历史 fund_watch 中的自选场外基金同步进统一自选表
	_, _ = s.db.Exec(`INSERT INTO stock_watch(kind, code, added_at)
		SELECT 'ofund', code, added_at FROM fund_watch ON CONFLICT(kind, code) DO NOTHING`)
	return nil
}

func (s *Store) StockWatched(ctx context.Context) ([]StockWatch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT w.kind, w.code,
		CASE WHEN w.kind='ofund' THEN COALESCE(f.name,'') ELSE COALESCE(n.name,'') END,
		w.added_at
		FROM stock_watch w
		LEFT JOIN security_name n ON n.code=w.code AND w.kind<>'ofund'
		LEFT JOIN fund_info f ON f.code=w.code AND w.kind='ofund'
		ORDER BY w.added_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StockWatch{}
	for rows.Next() {
		var w StockWatch
		if err := rows.Scan(&w.Kind, &w.Code, &w.Name, &w.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) WatchStock(ctx context.Context, kind, code string, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO stock_watch(kind, code, added_at) VALUES(?,?,?)
		ON CONFLICT(kind, code) DO UPDATE SET added_at=excluded.added_at`, kind, code, ts(now)); err != nil {
		return err
	}
	if kind == SecOFund {
		_, _ = s.db.ExecContext(ctx, `INSERT INTO fund_watch(code,added_at) VALUES(?,?) ON CONFLICT(code) DO NOTHING`, code, ts(now))
	}
	return nil
}

// WatchMarketStocks 批量加入股票与场内基金，并保留已有记录的加入时间。
func (s *Store) WatchMarketStocks(ctx context.Context, items []StockWatch, now time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO stock_watch(kind, code, added_at) VALUES(?,?,?) ON CONFLICT(kind, code) DO NOTHING`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	var added int64
	for _, item := range items {
		result, err := stmt.ExecContext(ctx, item.Kind, item.Code, ts(now))
		if err != nil {
			return 0, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		added += count
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return added, nil
}

func (s *Store) UnwatchStock(ctx context.Context, kind, code string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM stock_watch WHERE kind=? AND code=?`, kind, code); err != nil {
		return err
	}
	if kind == SecOFund {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM fund_watch WHERE code=?`, code)
	}
	return nil
}
