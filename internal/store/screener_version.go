package store

import (
	"context"
	"database/sql"
	"strconv"
)

const screenerDataVersionKey = "screener.data_version"

func (s *Store) bumpScreenerDataVersion(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	err = tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, screenerDataVersionKey).Scan(&raw)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	version, _ := strconv.ParseInt(raw, 10, 64)
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, screenerDataVersionKey, strconv.FormatInt(version+1, 10)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) screenerDataVersion(ctx context.Context) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, screenerDataVersionKey).Scan(&value)
	if err == sql.ErrNoRows {
		return "0", nil
	}
	return value, err
}
