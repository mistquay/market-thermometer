package importer

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

func readFundamentalCSV(in io.Reader, header []string, accept func([]string) error) error {
	csvReader := csv.NewReader(in)
	columns, err := csvReader.Read()
	if err != nil {
		return err
	}
	columns[0] = strings.TrimPrefix(columns[0], "\ufeff")
	if !slices.Equal(columns, header) {
		return fmt.Errorf("CSV 列应为 %s", strings.Join(header, ","))
	}
	for line := 2; ; line++ {
		row, err := csvReader.Read()
		if err == io.EOF {
			return nil
		}
		if err == nil {
			for i := range row {
				row[i] = strings.TrimSpace(row[i])
			}
			if ds.KindOf(row[0]) != ds.KindStock || strings.Trim(row[0], "0123456789") != "" {
				err = fmt.Errorf("无效股票代码 %q", row[0])
			} else {
				err = accept(row)
			}
		}
		if err != nil {
			return fmt.Errorf("CSV 第 %d 行: %w", line, err)
		}
	}
}

func ParseFundamentals(in io.Reader) ([]ds.Fundamental, error) {
	var out []ds.Fundamental
	err := readFundamentalCSV(in, []string{"code", "report_date", "published_at", "roe", "net_profit_yoy", "rev_yoy", "div_yield_ttm", "debt_ratio"}, func(r []string) error {
		if err := validateDates(r[1], r[2]); err != nil {
			return err
		}
		if r[2] < r[1] {
			return fmt.Errorf("披露日期早于报告期")
		}
		f := ds.Fundamental{Code: r[0], ReportDate: r[1], Published: r[2]}
		for i, target := range []**float64{&f.ROE, &f.ProfitYoY, &f.RevenueYoY, &f.DivYieldTTM, &f.DebtRatio} {
			if r[i+3] == "" {
				continue
			}
			v, err := strconv.ParseFloat(r[i+3], 64)
			if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
				return fmt.Errorf("无效数值 %q", r[i+3])
			}
			*target = &v
		}
		out = append(out, f)
		return nil
	})
	return out, err
}

func ParseCashDividends(in io.Reader) ([]ds.CashDividend, error) {
	var out []ds.CashDividend
	err := readFundamentalCSV(in, []string{"code", "ex_date", "report_date", "cash_per_share"}, func(r []string) error {
		if err := validateDates(r[1], r[2]); err != nil {
			return err
		}
		v, err := strconv.ParseFloat(r[3], 64)
		if err != nil || v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return fmt.Errorf("无效每股现金分红 %q", r[3])
		}
		out = append(out, ds.CashDividend{Code: r[0], ExDate: r[1], ReportDate: r[2], CashPerShare: v})
		return nil
	})
	return out, err
}

func validateDates(dates ...string) error {
	for _, date := range dates {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return err
		}
	}
	return nil
}
