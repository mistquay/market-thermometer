package store

import (
	"context"
	"database/sql"
	"time"

	ds "market-thermometer/internal/datasource"
)

func (s *Store) SaveFundamentals(ctx context.Context, items []ds.Fundamental, now time.Time) error {
	s.duckWriteMu.Lock()
	defer s.duckWriteMu.Unlock()
	tx, err := s.duck.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO stock_fundamental(code,report_date,published_at,roe,net_profit_yoy,rev_yoy,div_yield_ttm,debt_ratio,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(code,report_date) DO UPDATE SET published_at=excluded.published_at,
		roe=excluded.roe,net_profit_yoy=excluded.net_profit_yoy,rev_yoy=excluded.rev_yoy,
		div_yield_ttm=excluded.div_yield_ttm,debt_ratio=excluded.debt_ratio, updated_at=excluded.updated_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, item := range items {
		if _, err := stmt.ExecContext(ctx, item.Code, item.ReportDate, item.Published, np(item.ROE), np(item.ProfitYoY), np(item.RevenueYoY), np(item.DivYieldTTM), np(item.DebtRatio), ts(now)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bumpScreenerDataVersion(ctx)
}

func (s *Store) SaveCashDividends(ctx context.Context, items []ds.CashDividend) error {
	s.duckWriteMu.Lock()
	defer s.duckWriteMu.Unlock()
	tx, err := s.duck.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO stock_cash_dividend(code,ex_date,report_date,cash_per_share)
		SELECT ?,?,?,? WHERE ? <> '' OR NOT EXISTS (SELECT 1 FROM stock_cash_dividend WHERE code=? AND ex_date=? AND report_date <> '')
		ON CONFLICT(code,ex_date,report_date) DO UPDATE SET cash_per_share=excluded.cash_per_share`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, item := range items {
		if item.ReportDate != "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM stock_cash_dividend WHERE code=? AND ex_date=? AND report_date=''`, item.Code, item.ExDate); err != nil {
				return err
			}
		}
		if _, err := stmt.ExecContext(ctx, item.Code, item.ExDate, item.ReportDate, item.CashPerShare, item.ReportDate, item.Code, item.ExDate); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bumpScreenerDataVersion(ctx)
}

func (s *Store) FundamentalCodes(ctx context.Context, reportDate string) (map[string]bool, error) {
	rows, err := s.duck.QueryContext(ctx, `SELECT DISTINCT code FROM stock_fundamental WHERE (?='' OR report_date=?)`, reportDate, reportDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := make(map[string]bool)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes[code] = true
	}
	return codes, rows.Err()
}

func (s *Store) LatestDividendDate(ctx context.Context) (string, error) {
	var date string
	err := s.duck.QueryRowContext(ctx, `SELECT coalesce(max(ex_date),'') FROM stock_cash_dividend`).Scan(&date)
	return date, err
}

func (s *Store) FundamentalsForStock(ctx context.Context, code string) ([]ds.Fundamental, error) {
	rows, err := s.duck.QueryContext(ctx, `SELECT code,report_date,published_at,roe,net_profit_yoy,rev_yoy,div_yield_ttm,debt_ratio FROM stock_fundamental
		WHERE code=? ORDER BY published_at,report_date`, code)
	if err != nil {
		return nil, err
	}
	return scanFundamentals(rows)
}

func (s *Store) fundamentalsAt(ctx context.Context, date string) (map[string]ds.Fundamental, error) {
	rows, err := s.duck.QueryContext(ctx, `SELECT code,report_date,published_at,roe,net_profit_yoy,rev_yoy,div_yield_ttm,debt_ratio FROM (
		SELECT *, ROW_NUMBER() OVER(PARTITION BY code ORDER BY report_date DESC) AS rn FROM stock_fundamental WHERE published_at < ?
	) q WHERE rn=1`, date)
	if err != nil {
		return nil, err
	}
	items, err := scanFundamentals(rows)
	if err != nil {
		return nil, err
	}
	out := map[string]ds.Fundamental{}
	for _, item := range items {
		out[item.Code] = item
	}
	return out, nil
}

func scanFundamentals(rows *sql.Rows) ([]ds.Fundamental, error) {
	defer rows.Close()
	var items []ds.Fundamental
	for rows.Next() {
		var row ds.Fundamental
		if err := rows.Scan(&row.Code, &row.ReportDate, &row.Published, &row.ROE, &row.ProfitYoY, &row.RevenueYoY, &row.DivYieldTTM, &row.DebtRatio); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

func (s *Store) CashDividendsForStock(ctx context.Context, code string) ([]ds.CashDividend, error) {
	rows, err := s.duck.QueryContext(ctx, `SELECT ex_date,cash_per_share FROM stock_cash_dividend WHERE code=? ORDER BY ex_date`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []ds.CashDividend
	for rows.Next() {
		var row ds.CashDividend
		if err := rows.Scan(&row.ExDate, &row.CashPerShare); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

func (s *Store) dividendsTTMAt(ctx context.Context, date string) (map[string]float64, error) {
	at, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return nil, err
	}
	rows, err := s.duck.QueryContext(ctx, `SELECT code,SUM(cash_per_share) FROM stock_cash_dividend WHERE ex_date>? AND ex_date<=? GROUP BY code`, at.AddDate(-1, 0, 0).Format(time.DateOnly), date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var code string
		var total float64
		if err := rows.Scan(&code, &total); err != nil {
			return nil, err
		}
		out[code] = total
	}
	return out, rows.Err()
}
