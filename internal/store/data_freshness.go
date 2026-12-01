package store

import (
	"context"
	"database/sql"
)

type FreshStockCoverage struct {
	Latest  string
	Total   int
	Covered int
	Current int
}

func (s *Store) FreshStockCoverage(ctx context.Context, expected string) (FreshStockCoverage, error) {
	var out FreshStockCoverage
	var date sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT max(last_date), count(*),count(NULLIF(last_date,0)),
		coalesce(sum(CASE WHEN last_date>=? THEN 1 ELSE 0 END),0) FROM stock_list WHERE kind='stock' AND delisted=0`, dateInt(expected)).
		Scan(&date, &out.Total, &out.Covered, &out.Current)
	if date.Valid && date.Int64 > 0 {
		out.Latest = intDate(int(date.Int64))
	}
	return out, err
}

type FreshFundamentalCoverage struct {
	Report   string
	Dividend string
	Covered  int
	Current  int
}

func (s *Store) FreshFundamentalCoverage(ctx context.Context, expected string) (FreshFundamentalCoverage, error) {
	var out FreshFundamentalCoverage
	err := s.duck.QueryRowContext(ctx, `SELECT coalesce(max(report_date),''), (SELECT coalesce(max(ex_date),'') FROM stock_cash_dividend),
	 count(DISTINCT code), count(DISTINCT code) FILTER(WHERE report_date>=?) FROM stock_fundamental`, expected).
		Scan(&out.Report, &out.Dividend, &out.Covered, &out.Current)
	return out, err
}

func (s *Store) LatestIndexDates(ctx context.Context) (map[string]string, error) {
	rows, err := s.duck.QueryContext(ctx, `SELECT code, max(date) FROM index_bar GROUP BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var code, date string
		if err := rows.Scan(&code, &date); err != nil {
			return nil, err
		}
		out[code] = date
	}
	return out, rows.Err()
}
