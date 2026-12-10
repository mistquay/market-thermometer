package job

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/eastmoney"
	_ "market-thermometer/internal/datasource/stockdb" // 注册内置 stockdb 个股源（此前由 stockdb.LocalDividends 的直接调用顺带注册）
	"market-thermometer/internal/importer"
)

const (
	fundamentalLimit    = 300
	fundamentalBatch    = 50
	fundamentalCooldown = "fundamentals.online_cooldown"
	fundamentalCursor   = "fundamentals.online_cursor"
)

// StartFundamentalSync 先导入本地数据，再补齐重点股票缺少的报告期。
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
		_ = r.finishFundamentalSync(ctx, id, quarters)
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

func (r *Runner) runWeeklyFundamentals(ctx context.Context) error {
	quarters, err := fundamentalQuarters("", r.now())
	if err != nil {
		return err
	}
	ctx, id, err := r.begin(ctx, "fundamentals")
	if err != nil {
		return err
	}
	return r.finishFundamentalSync(ctx, id, quarters)
}

func (r *Runner) finishFundamentalSync(ctx context.Context, id int64, quarters []string) error {
	err := r.syncFundamental(ctx, quarters)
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

func (r *Runner) fundamentalTargets(ctx context.Context) ([]string, error) {
	priority, err := r.priorityStockTargets(ctx)
	if err != nil {
		return nil, err
	}
	portfolios, err := r.store.Portfolios(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range portfolios {
		for _, item := range p.Items {
			if item.Weight > 0 && item.Kind == ds.KindStock {
				priority[item.Code] = item.Kind
			}
		}
	}
	codes := make([]string, 0, fundamentalLimit)
	add := func(code string) {
		if len(codes) < fundamentalLimit && ds.KindOf(code) == ds.KindStock && strings.Trim(code, "0123456789") == "" {
			codes = append(codes, code)
		}
	}
	for _, code := range slices.Sorted(maps.Keys(priority)) {
		if priority[code] == ds.KindStock {
			add(code)
		}
	}
	if len(codes) == fundamentalLimit {
		return codes, nil
	}
	rows, _, err := r.store.BuildScreenerSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if (a.TotalMV == nil) != (b.TotalMV == nil) {
			return a.TotalMV != nil
		}
		if a.TotalMV != nil && *a.TotalMV != *b.TotalMV {
			return *a.TotalMV > *b.TotalMV
		}
		return a.Code < b.Code
	})
	for _, row := range rows {
		if len(codes) == fundamentalLimit {
			break
		}
		if row.Kind == ds.KindStock && !slices.Contains(codes, row.Code) {
			add(row.Code)
		}
	}
	return codes, nil
}

func importFundamentalFile[T any](path string, parse func(io.Reader) ([]T, error), save func([]T) error) (int, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	rows, err := parse(f)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return len(rows), save(rows)
}

// localDividendSource 是能从本地复权表读取现金分红的个股数据源（stockdb）。
type localDividendSource interface {
	LocalDividends(ctx context.Context, codes []string, from, to string) ([]ds.CashDividend, map[string]bool, error)
}

// localDividendSource 返回运行时个股数据源中的 stockdb 实例（地址跟随其 options.url）；
// 未在 stocks.sources 中启用或插件已停用时返回 nil，不再探测本机端口。
func (r *Runner) localDividendSource(ctx context.Context) localDividendSource {
	for _, s := range r.runtime(ctx).stocks {
		if src, ok := s.(localDividendSource); ok {
			return src
		}
	}
	return nil
}

func (r *Runner) syncFundamental(ctx context.Context, dates []string) error {
	defer r.stocksUpdated()
	first, _ := time.Parse(time.DateOnly, dates[len(dates)-1])
	dividendFrom := first.AddDate(-1, 0, 0).Format(time.DateOnly)
	end := ds.LatestFinalDate(r.now())
	codes, err := r.fundamentalTargets(ctx)
	if err != nil {
		return err
	}

	var local []ds.CashDividend
	var localCodes map[string]bool
	if src := r.localDividendSource(ctx); src != nil {
		local, localCodes, err = src.LocalDividends(ctx, codes, dividendFrom, end)
		if err != nil && ctx.Err() == nil {
			r.logf("本地 StockDB 复权未完全读取：%v", err)
		}
	}
	if len(local) > 0 {
		if err := r.store.SaveCashDividends(ctx, local); err != nil {
			return err
		}
		r.logf("✓ StockDB 现金分红，%d 条", len(local))
	}
	meta, _ := r.store.Paths()
	dir := filepath.Dir(meta)
	reports, err := importFundamentalFile(filepath.Join(dir, "fundamentals.csv"), importer.ParseFundamentals, func(rows []ds.Fundamental) error {
		return r.store.SaveFundamentals(ctx, rows, r.now())
	})
	if err != nil {
		return fmt.Errorf("导入 fundamentals.csv: %w", err)
	}
	dividends, err := importFundamentalFile(filepath.Join(dir, "dividends.csv"), importer.ParseCashDividends, func(rows []ds.CashDividend) error {
		return r.store.SaveCashDividends(ctx, rows)
	})
	if err != nil {
		return fmt.Errorf("导入 dividends.csv: %w", err)
	}
	r.logf("离线 CSV 导入 %d 条财报、%d 条现金分红", reports, dividends)
	if len(codes) == 0 {
		return nil
	}
	return r.syncOnlineFundamental(ctx, dates, codes, localCodes, dividendFrom, end)
}

func (r *Runner) syncOnlineFundamental(ctx context.Context, dates, codes []string, offlineDividends map[string]bool, dividendFrom, end string) error {
	if wait, err := r.store.Setting(ctx, fundamentalCooldown); err != nil {
		return err
	} else if until, err := time.Parse(time.RFC3339, wait); err == nil && r.now().Before(until) {
		return fmt.Errorf("东财财报冷却中，%s 后可继续", until.In(ds.Shanghai).Format("15:04"))
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(dates, ",")+";"+strings.Join(codes, ","))))
	value, err := r.store.Setting(ctx, fundamentalCursor)
	if err != nil {
		return err
	}
	previous, stepText, _ := strings.Cut(value, ":")
	var resume int
	if previous == key {
		resume, _ = strconv.Atoi(stepText)
	}
	total := ((len(codes) + fundamentalBatch - 1) / fundamentalBatch) * (len(dates) + 1)
	r.update(func(s *Status) { s.Total, s.Done = total, resume })
	known := make(map[string]map[string]bool, len(dates))
	for _, date := range dates {
		known[date], err = r.store.FundamentalCodes(ctx, date)
		if err != nil {
			return err
		}
	}
	source := &eastmoney.FundamentalSource{}
	step := 0
	for batch := range slices.Chunk(codes, fundamentalBatch) {
		for _, date := range append(slices.Clone(dates), "") {
			step++
			if step <= resume {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			title, excluded := date, known[date]
			if date == "" {
				title, excluded = "现金分红", offlineDividends
			}
			r.update(func(s *Status) { s.Current = title })
			filtered := slices.DeleteFunc(slices.Clone(batch), func(code string) bool { return excluded[code] })
			if len(filtered) > 0 {
				source.Codes = filtered
				if err := r.syncFundamentalBatch(ctx, source, date, dividendFrom, end); err != nil {
					return err
				}
			}
			if err := r.store.SetSetting(ctx, fundamentalCursor, key+":"+strconv.Itoa(step)); err != nil {
				return err
			}
			r.update(func(s *Status) { s.Done++ })
		}
	}
	return r.store.SetSetting(ctx, fundamentalCursor, "")
}

func (r *Runner) syncFundamentalBatch(ctx context.Context, source *eastmoney.FundamentalSource, date, dividendFrom, end string) error {
	var fetchErr error
	if date == "" {
		rows, err := source.Dividends(ctx, dividendFrom, end)
		fetchErr = err
		if err == nil {
			r.logf("✓ 东财现金分红，%d 条", len(rows))
			return r.store.SaveCashDividends(ctx, rows)
		}
	} else {
		rows, err := source.Quarter(ctx, date)
		fetchErr = err
		if err == nil {
			r.logf("✓ 东财 %s 财报，%d 条", date, len(rows))
			return r.store.SaveFundamentals(ctx, rows, r.now())
		}
	}
	if ctx.Err() == nil {
		until := r.now().Add(10 * time.Minute).Format(time.RFC3339)
		return errors.Join(fetchErr, r.store.SetSetting(ctx, fundamentalCooldown, until))
	}
	return fetchErr
}
