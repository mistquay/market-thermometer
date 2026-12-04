package okx

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

var _ ds.PerpSource = (*Source)(nil)
var _ ds.LongShortRatioSource = (*Source)(nil)
var _ ds.ContractValueSource = (*Source)(nil)

// X2 永续合约公共行情（无需 API Key）：成交价 K 线复用 history-candles（instId=...-SWAP），
// 资金费率历史 /api/v5/public/funding-rate-history，持仓量 /api/v5/rubik/stat/contracts/open-interest-volume。
// 多空账户比 /api/v5/rubik/stat/contracts/long-short-account-ratio（X4）；MarkKlines 留待后续。

// rubikPace：rubik 统计序列限速 5 次/2 秒（按 IP），用更保守的 500ms 间隔。
const rubikPace = 500 * time.Millisecond

// PerpInstID 把统一写法 BTCUSDT 转成 OKX 永续 BTC-USDT-SWAP。
func PerpInstID(symbol string) string { return InstID(symbol) + "-SWAP" }

// PerpKlines 返回 [from,to) 内已收盘的永续成交价 K 线，升序；单次最多 ds.PerpMaxPages 页。
// 成交量取 volCcy（币数）：-SWAP 的 vol 是张数（1 张 = 0.01 BTC 等），不能当币数用。
func (s *Source) PerpKlines(ctx context.Context, symbol, interval string, from, to int64) ([]ds.Kline, error) {
	return s.klines(ctx, PerpInstID(symbol), interval, from, to, ds.PerpMaxPages, true)
}

// FundingHistory 按 after 向前翻页，返回 [from,to) 内的资金费率，升序。
func (s *Source) FundingHistory(ctx context.Context, symbol string, from, to int64) ([]ds.FundingRate, error) {
	var out []ds.FundingRate
	for page, after := 0, to; after > from && page < ds.PerpMaxPages; page++ {
		data, err := s.fetch(ctx, fmt.Sprintf("/api/v5/public/funding-rate-history?instId=%s&after=%d&limit=100", PerpInstID(symbol), after), 200*time.Millisecond)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			break
		}
		oldest := after
		for _, d := range data {
			var row struct {
				FundingRate string `json:"fundingRate"`
				FundingTime string `json:"fundingTime"`
			}
			if err := json.Unmarshal(d, &row); err != nil {
				return nil, fmt.Errorf("okx: funding decode %s: %w", d, err)
			}
			t, err := strconv.ParseInt(row.FundingTime, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("okx: funding time %q: %w", row.FundingTime, err)
			}
			rate, err := strconv.ParseFloat(row.FundingRate, 64)
			if err != nil {
				return nil, fmt.Errorf("okx: funding rate %q: %w", row.FundingRate, err)
			}
			if t >= from && t < to {
				out = append(out, ds.FundingRate{T: t, Rate: rate})
			}
			oldest = min(oldest, t)
		}
		if len(data) < 100 || oldest >= after {
			break
		}
		after = oldest
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out, nil
}

// oiPeriods：rubik 持仓量仅支持这些粒度（5m 最多查 2 天、1H 最多 30 天、1D 最多 180 天）。
var oiPeriods = map[string]bool{"5m": true, "1H": true, "1D": true}

// OpenInterestHistory 返回 [from,to) 内的 rubik 持仓量序列，升序；按 end 向前翻页。
// rubik 只提供 USD 口径持仓量（oi）与交易量（vol）：OIUSD 取 oi，币本位 OI 不可得置 nil（入库 NULL）。
func (s *Source) OpenInterestHistory(ctx context.Context, symbol, period string, from, to int64) ([]ds.OpenInterest, error) {
	if !oiPeriods[period] {
		return nil, fmt.Errorf("okx: unsupported oi period %q", period)
	}
	ccy := strings.SplitN(InstID(symbol), "-", 2)[0]
	var out []ds.OpenInterest
	for page, end := 0, to; end > from && page < ds.PerpMaxPages; page++ {
		data, err := s.fetch(ctx, fmt.Sprintf("/api/v5/rubik/stat/contracts/open-interest-volume?ccy=%s&period=%s&begin=%d&end=%d", ccy, period, from, end), rubikPace)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			break
		}
		oldest := end
		for _, d := range data {
			var row []string
			if err := json.Unmarshal(d, &row); err != nil {
				return nil, fmt.Errorf("okx: oi decode %s: %w", d, err)
			}
			if len(row) < 2 {
				return nil, fmt.Errorf("okx: oi row %s", d)
			}
			t, err := strconv.ParseInt(row[0], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("okx: oi time %q: %w", row[0], err)
			}
			oiUSD, err := strconv.ParseFloat(row[1], 64)
			if err != nil {
				return nil, fmt.Errorf("okx: oi usd %q: %w", row[1], err)
			}
			if t >= from && t < to && t < end {
				out = append(out, ds.OpenInterest{T: t, OIUSD: oiUSD})
			}
			oldest = min(oldest, t)
		}
		if oldest <= from || oldest >= end {
			break
		}
		end = oldest
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out, nil
}

// LongShortRatio 返回 [from,to) 内的 rubik 多空账户比序列，升序；按 end 向前翻页，沿用 rubik 500ms 限速与粒度窗口。
// rubik 只提供比值 [ts, ratio]（多头账户数/空头账户数），多/空占比不可得置 nil（入库 NULL，不用 0 冒充）。
func (s *Source) LongShortRatio(ctx context.Context, symbol, period string, from, to int64) ([]ds.LongShort, error) {
	if !oiPeriods[period] {
		return nil, fmt.Errorf("okx: unsupported lsr period %q", period)
	}
	ccy := strings.SplitN(InstID(symbol), "-", 2)[0]
	var out []ds.LongShort
	for page, end := 0, to; end > from && page < ds.PerpMaxPages; page++ {
		data, err := s.fetch(ctx, fmt.Sprintf("/api/v5/rubik/stat/contracts/long-short-account-ratio?ccy=%s&period=%s&begin=%d&end=%d", ccy, period, from, end), rubikPace)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			break
		}
		oldest := end
		for _, d := range data {
			var row []string
			if err := json.Unmarshal(d, &row); err != nil {
				return nil, fmt.Errorf("okx: lsr decode %s: %w", d, err)
			}
			if len(row) < 2 {
				return nil, fmt.Errorf("okx: lsr row %s", d)
			}
			t, err := strconv.ParseInt(row[0], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("okx: lsr time %q: %w", row[0], err)
			}
			ratio, err := strconv.ParseFloat(row[1], 64)
			if err != nil {
				return nil, fmt.Errorf("okx: lsr ratio %q: %w", row[1], err)
			}
			if t >= from && t < to && t < end {
				out = append(out, ds.LongShort{T: t, Ratio: ratio})
			}
			oldest = min(oldest, t)
		}
		if oldest <= from || oldest >= end {
			break
		}
		end = oldest
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out, nil
}

// ContractValue 返回永续合约每张对应的币数 ctVal（RQ1）。public/instruments 每品种只请求一次并缓存；
// 用 GetBodyOnce 单次不重试，遇到 403/451/429 等任何失败立即返回错误，调用方按「取不到 ctVal」处理。
func (s *Source) ContractValue(ctx context.Context, symbol string) (float64, error) {
	instID := PerpInstID(symbol)
	s.ctValMu.Lock()
	if v, ok := s.ctVal[instID]; ok {
		s.ctValMu.Unlock()
		return v, nil
	}
	s.ctValMu.Unlock()
	if err := s.pace(ctx, 200*time.Millisecond); err != nil {
		return 0, err
	}
	body, err := ds.GetBodyOnce(ctx, s.http, s.base+"/api/v5/public/instruments?instType=SWAP&instId="+instID, nil)
	if err != nil {
		return 0, fmt.Errorf("okx instruments %s: %w", instID, err)
	}
	var r struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
		Data []struct {
			CtVal string `json:"ctVal"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return 0, fmt.Errorf("okx instruments decode %.200s: %w", body, err)
	}
	if r.Code != "0" || len(r.Data) == 0 {
		return 0, fmt.Errorf("okx instruments %s: code %s %s", instID, r.Code, r.Msg)
	}
	v, err := strconv.ParseFloat(r.Data[0].CtVal, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("okx instruments %s: bad ctVal %q", instID, r.Data[0].CtVal)
	}
	s.ctValMu.Lock()
	if s.ctVal == nil {
		s.ctVal = map[string]float64{}
	}
	s.ctVal[instID] = v
	s.ctValMu.Unlock()
	return v, nil
}
