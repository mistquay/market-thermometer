package job

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"market-thermometer/internal/backtest"
)

// cryptoBacktestPoints 从本地 DuckDB crypto_bar 读取加密交易对 1d K 线（UTC 日界）作为自定义策略回测序列。
// 只读本地库：不发网络请求；未收盘的当日 K 线剔除；指定交易所时只用该交易所，否则按本地读取顺序选首个有数据的交易所（不跨所拼接）。
func (r *Runner) cryptoBacktestPoints(ctx context.Context, spec backtest.CustomSpec) ([]backtest.CustomSeriesPoint, backtest.CustomSpec, error) {
	t := spec.Target
	venues := []string{t.Venue}
	if t.Venue == "" {
		venues = r.store.CryptoReadOrder(t.Market)
		for _, v := range backtest.CryptoVenues {
			if !slices.Contains(venues, v) {
				venues = append(venues, v)
			}
		}
	}
	day := 24 * time.Hour.Milliseconds()
	closedBefore := r.now().UnixMilli() - day // T 为日 K 开盘时刻，T+1 天之前的才已收盘
	for _, venue := range venues {
		if venue == "" {
			continue
		}
		bars, err := r.store.CryptoBars(ctx, venue, t.Market, t.Code, "1d", 0, 0)
		if err != nil {
			return nil, spec, err
		}
		pts := make([]backtest.CustomSeriesPoint, 0, len(bars))
		for _, b := range bars {
			if b.T > closedBefore || !(b.Close > 0) {
				continue
			}
			high, low := max(b.High, b.Open, b.Close), b.Low
			if !(low > 0) || low > min(b.Open, b.Close) {
				low = min(b.Open, b.Close)
			}
			pts = append(pts, backtest.CustomSeriesPoint{
				Date: time.UnixMilli(b.T).UTC().Format(time.DateOnly), Open: b.Open, Close: b.Close, High: high, Low: low,
				Volume: b.Volume, VolumeKnown: true, ThermoTS: math.NaN(), ThermoV: math.NaN(), PE: math.NaN(), PB: math.NaN(),
			})
		}
		if len(pts) == 0 {
			continue
		}
		spec.Target.Venue = venue
		if spec.Target.Name == "" {
			market := "现货"
			if t.Market == "perp" {
				market = "永续"
			}
			spec.Target.Name = fmt.Sprintf("%s %s %s", t.Code, map[string]string{"okx": "OKX", "binance": "币安"}[venue], market)
		}
		return pts, spec, nil
	}
	market := "现货"
	if t.Market == "perp" {
		market = "永续（需在设置中启用永续合约同步）"
	}
	return nil, spec, fmt.Errorf("本地没有 %s 的%s日 K 线，请先在加密行情页同步历史数据", t.Code, market)
}
