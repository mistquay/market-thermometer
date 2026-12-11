package store

import (
	"context"
	"database/sql"
	"errors"
)

// P10-B2：AI 每日用量计数（按北京时间自然日 + 用途），用于对话配额。
func (s *Store) migrateAIUsage() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS ai_usage_daily (
		day   TEXT NOT NULL,
		kind  TEXT NOT NULL,
		count INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (day, kind)
	)`)
	return err
}

// ConsumeAIUsage 在未达上限时把当日计数加 1 并返回新计数；已达上限时 ok=false 且不计数。
func (s *Store) ConsumeAIUsage(ctx context.Context, day, kind string, limit int) (int, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	var used int
	if err := tx.QueryRowContext(ctx, `SELECT count FROM ai_usage_daily WHERE day=? AND kind=?`, day, kind).Scan(&used); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	if limit > 0 && used >= limit {
		return used, false, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ai_usage_daily(day,kind,count) VALUES(?,?,1)
		ON CONFLICT(day,kind) DO UPDATE SET count=count+1`, day, kind); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return used + 1, true, nil
}

// AIUsage 返回某日某用途的已用次数。
func (s *Store) AIUsage(ctx context.Context, day, kind string) (int, error) {
	var used int
	err := s.db.QueryRowContext(ctx, `SELECT count FROM ai_usage_daily WHERE day=? AND kind=?`, day, kind).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return used, err
}

// AIUsageSince 汇总 fromDay（含）以来各用途的次数（day 为北京时间 YYYY-MM-DD，按字典序比较）。
// v4 P2：AI 解读的用途记为 insight:<kind>，对话仍为 chat。
func (s *Store) AIUsageSince(ctx context.Context, fromDay string) (map[string]int, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT kind, SUM(count) FROM ai_usage_daily WHERE day >= ? GROUP BY kind`, fromDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var kind string
		var n int
		if err := rows.Scan(&kind, &n); err != nil {
			return nil, err
		}
		out[kind] = n
	}
	return out, rows.Err()
}
