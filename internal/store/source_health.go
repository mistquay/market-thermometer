package store

import (
	"context"
	"database/sql"
	"time"

	ds "market-thermometer/internal/datasource"
)

func (s *Store) migrateSourceHealth() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS source_health (host TEXT PRIMARY KEY, requests INTEGER NOT NULL, successes INTEGER NOT NULL, failures INTEGER NOT NULL, forbidden INTEGER NOT NULL, not_implemented INTEGER NOT NULL, last_status INTEGER NOT NULL, last_ms INTEGER NOT NULL, last_at TEXT NOT NULL)`)
	return err
}

// AccumulateSourceHealth 把一批增量（ds.DrainSourceHealth 的结果）累加进 source_health：
// 计数相加，最近一次状态只在增量更新时覆盖。累加而非覆盖，进程重启或将来多个进程同时上报
// 都不会把库里的历史清零（目前只有 mt serve 定时写库）。last_at 统一按 UTC、秒精度的 RFC3339 存储，可直接按字符串比较。
func (s *Store) AccumulateSourceHealth(ctx context.Context, deltas []ds.SourceHealth) error {
	if len(deltas) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range deltas {
		if d.Host == "" {
			continue
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO source_health(host,requests,successes,failures,forbidden,not_implemented,last_status,last_ms,last_at) VALUES(?,?,?,?,?,?,?,?,?)
ON CONFLICT(host) DO UPDATE SET
  requests=source_health.requests+excluded.requests,
  successes=source_health.successes+excluded.successes,
  failures=source_health.failures+excluded.failures,
  forbidden=source_health.forbidden+excluded.forbidden,
  not_implemented=source_health.not_implemented+excluded.not_implemented,
  last_status=CASE WHEN excluded.last_at>=source_health.last_at THEN excluded.last_status ELSE source_health.last_status END,
  last_ms=CASE WHEN excluded.last_at>=source_health.last_at THEN excluded.last_ms ELSE source_health.last_ms END,
  last_at=CASE WHEN excluded.last_at>=source_health.last_at THEN excluded.last_at ELSE source_health.last_at END`,
			d.Host, d.Requests, d.Successes, d.Failures, d.Forbidden, d.NotImpl, d.LastStatus, d.LastMs, d.LastAt.UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SourceHealth 返回库内累计的各上游健康统计（按主机排序）。
func (s *Store) SourceHealth(ctx context.Context) ([]ds.SourceHealth, error) {
	return querySourceHealth(ctx, s.readDB)
}

func querySourceHealth(ctx context.Context, db *sql.DB) ([]ds.SourceHealth, error) {
	rows, err := db.QueryContext(ctx, `SELECT host,requests,successes,failures,forbidden,not_implemented,last_status,last_ms,last_at FROM source_health ORDER BY host`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ds.SourceHealth
	for rows.Next() {
		var item ds.SourceHealth
		var at string
		if err := rows.Scan(&item.Host, &item.Requests, &item.Successes, &item.Failures, &item.Forbidden, &item.NotImpl, &item.LastStatus, &item.LastMs, &at); err != nil {
			return nil, err
		}
		item.LastAt, _ = time.Parse(time.RFC3339, at)
		out = append(out, item)
	}
	return out, rows.Err()
}
