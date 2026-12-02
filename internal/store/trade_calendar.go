package store

import (
	"context"
	"database/sql"
	"time"
)

func (s *Store) migrateTradeCalendar() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS trade_calendar (trade_date TEXT PRIMARY KEY, is_open INTEGER NOT NULL, source TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM trade_calendar WHERE source='builtin' AND trade_date < '2026-01-01'`)
	return err
}

// TradingDaysBetween reads known open dates without filling or mutating the calendar.
func (s *Store) TradingDaysBetween(ctx context.Context, from, to string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT trade_date FROM trade_calendar WHERE is_open=1 AND trade_date>=? AND trade_date<=? ORDER BY trade_date`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var dates []string
	for rows.Next() {
		var date string
		if err := rows.Scan(&date); err != nil {
			return nil, err
		}
		dates = append(dates, date)
	}
	return dates, rows.Err()
}

var builtInClosures = map[string]struct{}{
	"2026-01-01": {}, "2026-02-16": {}, "2026-02-17": {}, "2026-02-18": {}, "2026-04-06": {}, "2026-05-01": {}, "2026-06-19": {}, "2026-09-25": {}, "2026-10-01": {}, "2026-10-02": {}, "2026-10-05": {}, "2026-10-06": {}, "2026-10-07": {},
	"2027-01-01": {}, "2027-02-08": {}, "2027-02-09": {}, "2027-02-10": {}, "2027-04-05": {}, "2027-05-03": {}, "2027-06-09": {}, "2027-09-15": {}, "2027-10-01": {}, "2027-10-04": {}, "2027-10-05": {}, "2027-10-06": {}, "2027-10-07": {},
}

func IsBuiltInClosure(date string) bool {
	_, ok := builtInClosures[date]
	return ok
}

func (s *Store) IsTradingDay(ctx context.Context, date string) (bool, error) {
	var open int
	err := s.db.QueryRowContext(ctx, `SELECT is_open FROM trade_calendar WHERE trade_date=?`, date).Scan(&open)
	if err == nil {
		return open != 0, nil
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	day, parseErr := time.Parse(time.DateOnly, date)
	if parseErr != nil {
		return false, parseErr
	}
	isOpen := day.Weekday() != time.Saturday && day.Weekday() != time.Sunday
	if _, closed := builtInClosures[date]; closed {
		isOpen = false
	}
	_, err = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO trade_calendar(trade_date,is_open,source,updated_at) VALUES(?,?,?,?)`, date, boolInt(isOpen), "builtin", time.Now().UTC().Format(time.RFC3339))
	return isOpen, err
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
