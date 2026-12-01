package job

import (
	"context"
	"fmt"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/eastmoney"
)

// StartFundamentalSync 补齐最近两个报告期，或按指定起始季度回填。
func (r *Runner) StartFundamentalSync(from string) (*Status, error) {
	quarters, err := fundamentalQuarters(from, r.now())
	if err != nil {
		return nil, err
	}
	ctx, id, err := r.begin(context.Background(), "fundamentals")
	if err != nil {
		return nil, err
	}
	initial := r.Current()
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		_ = r.finishFundamentalSync(ctx, id, &eastmoney.FundamentalSource{}, quarters, "")
	}()
	return initial, nil
}

func fundamentalQuarters(from string, now time.Time) ([]string, error) {
	local := now.In(ds.Shanghai)
	currentQuarter := time.Date(local.Year(), (local.Month()-1)/3*3+1, 1, 0, 0, 0, 0, ds.Shanghai)
	start := currentQuarter.AddDate(0, -3, -1).Format(time.DateOnly)
	if from != "" {
		start = from
	}
	var dates []string
	for q := range 24 {
		date := currentQuarter.AddDate(0, -3*q, -1).Format(time.DateOnly)
		if date < start {
			break
		}
		dates = append(dates, date)
	}
	if len(dates) == 0 || dates[len(dates)-1] != start {
		return nil, fmt.Errorf("请选择最近六年内已结束的报告期末日期")
	}
	return dates, nil
}

type fundamentalInput interface {
	Quarter(context.Context, string) ([]ds.Fundamental, error)
	Dividends(context.Context, string, string) ([]ds.CashDividend, error)
}

func (r *Runner) runWeeklyFundamentals(ctx context.Context) error {
	quarters, err := fundamentalQuarters("", r.now())
	if err != nil {
		return err
	}
	latestDividend, err := r.store.LatestDividendDate(ctx)
	if err != nil {
		return err
	}
	var from string
	if date, err := time.Parse(time.DateOnly, latestDividend); err == nil {
		from = date.AddDate(0, 0, -30).Format(time.DateOnly)
	}
	ctx, id, err := r.begin(ctx, "fundamentals")
	if err != nil {
		return err
	}
	return r.finishFundamentalSync(ctx, id, &eastmoney.FundamentalSource{}, quarters, from)
}

func (r *Runner) finishFundamentalSync(ctx context.Context, id int64, source fundamentalInput, quarters []string, dividendFrom string) error {
	err := r.syncFundamental(ctx, source, quarters, dividendFrom)
	state, detail := "done", "财报与现金分红同步完成"
	if err != nil {
		state, detail = "partial", err.Error()
		r.logf("✗ %s", detail)
	}
	if r.finish(id, state, detail).State == "canceled" {
		return ErrJobCanceled
	}
	return err
}

func (r *Runner) syncFundamental(ctx context.Context, source fundamentalInput, dates []string, dividendFrom string) error {
	r.update(func(s *Status) { s.Total = len(dates) + 1 })
	defer r.stocksUpdated()
	for _, d := range dates {
		r.update(func(s *Status) { s.Current = d })
		rows, err := source.Quarter(ctx, d)
		if err != nil {
			return fmt.Errorf("%s 财报: %w", d, err)
		}
		if err := r.store.SaveFundamentals(ctx, rows, r.now()); err != nil {
			return err
		}
		r.logf("✓ %s 财报，%d 条", d, len(rows))
		r.update(func(s *Status) { s.Done++ })
	}
	first, _ := time.Parse(time.DateOnly, dates[len(dates)-1])
	end := ds.LatestFinalDate(r.now())
	if dividendFrom == "" || dividendFrom > end {
		dividendFrom = first.AddDate(-1, 0, 0).Format(time.DateOnly)
	}
	r.update(func(s *Status) { s.Current = "现金分红" })
	rows, err := source.Dividends(ctx, dividendFrom, end)
	if err != nil {
		return err
	}
	if err := r.store.SaveCashDividends(ctx, rows); err != nil {
		return err
	}
	r.logf("✓ 现金分红，%d 条", len(rows))
	r.update(func(s *Status) { s.Done++ })
	return nil
}
