package job

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/indicator"
	"market-thermometer/internal/store"
)

type CryptoTrend struct {
	Interval string   `json:"interval"`
	Trend    string   `json:"trend"`
	RSI      *float64 `json:"rsi"`
	MACD     string   `json:"macd"`
	AsOf     int64    `json:"asOf"`
}

type CryptoResonance struct {
	Periods []CryptoTrend `json:"periods"`
	Up      int           `json:"up"`
	Down    int           `json:"down"`
	Ready   int           `json:"ready"`
	// Derivatives 为 X4 合约共振信号（永续启用且品种已配置时由 Web 层填充，否则 null）；不影响旧字段。
	Derivatives *CryptoDerivativesSummary `json:"derivatives"`
}

func LoadCryptoResonance(ctx context.Context, st *store.Store, symbol string, now time.Time) (CryptoResonance, error) {
	const lookback = 160
	periods := [...]string{"15m", "1h", "4h", "1d"}
	var hourly []ds.Kline
	var out CryptoResonance
	for _, interval := range periods {
		limit := lookback
		if interval == "1h" {
			limit = 4*lookback + 3
		}
		cutoff := now.UnixMilli() - ds.KlineIntervals[interval].Milliseconds() + 1
		bars, err := st.KlinesBefore(ctx, symbol, interval, cutoff, limit)
		if err != nil {
			return CryptoResonance{}, err
		}
		if interval == "1h" {
			hourly = bars
			bars = bars[max(0, len(bars)-lookback):]
		}
		if interval == "4h" {
			bars = mergeCryptoFourHours(cryptoFourHours(hourly), bars)
		}
		trend := cryptoTrend(interval, bars)
		out.Periods = append(out.Periods, trend)
		if trend.Trend != "unavailable" {
			out.Ready++
		}
		switch trend.Trend {
		case "up":
			out.Up++
		case "down":
			out.Down++
		}
	}
	return out, nil
}

// cryptoFourHours 只聚合 UTC 对齐的四根连续已收盘小时线。
func cryptoFourHours(hourly []ds.Kline) []ds.Kline {
	hour, four := time.Hour.Milliseconds(), (4 * time.Hour).Milliseconds()
	var out []ds.Kline
	for i := 0; i+3 < len(hourly); i++ {
		a, b, c, d := hourly[i], hourly[i+1], hourly[i+2], hourly[i+3]
		if a.T%four != 0 || b.T != a.T+hour || c.T != b.T+hour || d.T != c.T+hour {
			continue
		}
		out = append(out, ds.Kline{T: a.T, Open: a.Open, High: max(a.High, b.High, c.High, d.High), Low: min(a.Low, b.Low, c.Low, d.Low),
			Close: d.Close, Volume: a.Volume + b.Volume + c.Volume + d.Volume, Quote: a.Quote + b.Quote + c.Quote + d.Quote})
		i += 3
	}
	return out
}

func mergeCryptoFourHours(derived, native []ds.Kline) []ds.Kline {
	byTime := make(map[int64]ds.Kline, len(derived)+len(native))
	for _, series := range [][]ds.Kline{derived, native} {
		for _, bar := range series {
			byTime[bar.T] = bar
		}
	}
	bars := make([]ds.Kline, 0, len(byTime))
	for _, bar := range byTime {
		bars = append(bars, bar)
	}
	slices.SortFunc(bars, func(a, b ds.Kline) int { return cmp.Compare(a.T, b.T) })
	return bars[max(0, len(bars)-160):]
}

func cryptoTrend(interval string, bars []ds.Kline) CryptoTrend {
	out := CryptoTrend{Interval: interval, Trend: "unavailable", MACD: "unavailable"}
	closes := make([]float64, 0, len(bars))
	for _, bar := range bars {
		if bar.Close > 0 && !math.IsInf(bar.Close, 0) {
			closes = append(closes, bar.Close)
			out.AsOf = bar.T + ds.KlineIntervals[interval].Milliseconds()
		}
	}
	last := len(closes) - 1
	if last >= 14 {
		out.RSI = new(indicator.RSI(closes, 14)[last])
	}
	if last >= 33 {
		fast, slow := indicator.EMA(closes, 12), indicator.EMA(closes, 26)
		for i := range fast {
			fast[i] -= slow[i]
		}
		out.MACD = cryptoDirection(fast[last]-indicator.EMA(fast, 9)[last], closes[last]*1e-9)
	}
	if last >= 49 {
		short, long := indicator.SMA(closes, 20)[last], indicator.SMA(closes, 50)[last]
		eps := closes[last] * 1e-9
		out.Trend = cryptoDirection(short-long, eps)
		if out.Trend != cryptoDirection(closes[last]-short, eps) {
			out.Trend = "flat"
		}
	}
	return out
}

func cryptoDirection(value, eps float64) string {
	switch {
	case value > eps:
		return "up"
	case value < -eps:
		return "down"
	default:
		return "flat"
	}
}
