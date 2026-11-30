package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"market-thermometer/internal/backtest"
)

const customStrategySchema = `
CREATE TABLE IF NOT EXISTS custom_strategy (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  name        TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  spec_json   TEXT NOT NULL,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);
`

func (s *Store) migrateCustomStrategy() error {
	_, err := s.db.Exec(customStrategySchema)
	return err
}

// CustomStrategyItem 是一条已保存的自定义可视化策略。
type CustomStrategyItem struct {
	ID          int64               `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Spec        backtest.CustomSpec `json:"spec"`
	CreatedAt   string              `json:"createdAt"`
	UpdatedAt   string              `json:"updatedAt"`
}

func (s *Store) ListCustomStrategies(ctx context.Context) ([]CustomStrategyItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, description, spec_json, created_at, updated_at FROM custom_strategy ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CustomStrategyItem{}
	for rows.Next() {
		var it CustomStrategyItem
		var js string
		if err := rows.Scan(&it.ID, &it.Name, &it.Description, &js, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(js), &it.Spec); err != nil {
			continue
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) SaveCustomStrategy(ctx context.Context, it CustomStrategyItem, now time.Time) (int64, error) {
	b, err := json.Marshal(it.Spec)
	if err != nil {
		return 0, err
	}
	nowStr := ts(now)
	if it.ID > 0 {
		res, err := s.db.ExecContext(ctx, `UPDATE custom_strategy SET name=?, description=?, spec_json=?, updated_at=? WHERE id=?`,
			it.Name, it.Description, string(b), nowStr, it.ID)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, sql.ErrNoRows
		}
		return it.ID, nil
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO custom_strategy(name, description, spec_json, created_at, updated_at) VALUES(?,?,?,?,?)`,
		it.Name, it.Description, string(b), nowStr, nowStr)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteCustomStrategy(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM custom_strategy WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
