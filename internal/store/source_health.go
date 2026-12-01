package store

import (
	"context"
	"time"

	ds "market-thermometer/internal/datasource"
)

func (s *Store) migrateSourceHealth() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS source_health (host TEXT PRIMARY KEY, requests INTEGER NOT NULL, successes INTEGER NOT NULL, failures INTEGER NOT NULL, forbidden INTEGER NOT NULL, not_implemented INTEGER NOT NULL, last_status INTEGER NOT NULL, last_ms INTEGER NOT NULL, last_at TEXT NOT NULL)`)
	return err
}

func (s *Store) SaveSourceHealth(ctx context.Context, items []ds.SourceHealth, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range items {
		_, err = tx.ExecContext(ctx, `INSERT INTO source_health(host,requests,successes,failures,forbidden,not_implemented,last_status,last_ms,last_at) VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(host) DO UPDATE SET requests=excluded.requests,successes=excluded.successes,failures=excluded.failures,forbidden=excluded.forbidden,not_implemented=excluded.not_implemented,last_status=excluded.last_status,last_ms=excluded.last_ms,last_at=excluded.last_at`, item.Host, item.Requests, item.Successes, item.Failures, item.Forbidden, item.NotImpl, item.LastStatus, item.LastMs, item.LastAt.UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SourceHealth(ctx context.Context) ([]ds.SourceHealth, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT host,requests,successes,failures,forbidden,not_implemented,last_status,last_ms,last_at FROM source_health ORDER BY host`)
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
