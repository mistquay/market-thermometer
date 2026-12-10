package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type GlobalMarketDef struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Unit   string `json:"unit"`
	Symbol string `json:"-"`
}

var GlobalMarkets = []GlobalMarketDef{
	{"SPX", "标普500", "点", "^GSPC"},
	{"NDX", "纳斯达克100", "点", "^NDX"},
	{"HSTECH", "恒生科技", "点", "hkHSTECH"},
	{"US10Y", "美债10年期收益率", "%", "^TNX"},
	{"DXY", "美元指数", "点", "DX-Y.NYB"},
	{"GOLD", "COMEX 黄金连续", "美元/盎司", "GC=F"},
	{"VIX", "VIX 波动率指数", "点", "^VIX"},
}

func FetchGlobalIndex(ctx context.Context, client *http.Client, def GlobalMarketDef, from, to time.Time) (string, []IndexDailyBar, error) {
	if def.Code == "HSTECH" {
		bars, err := fetchTencentIndexBars(ctx, client, TencentKline, def.Symbol, from, to, to.AddDate(0, 0, 1)) // 同一腾讯主机，共用熔断
		return "tencent", bars, err
	}
	params := url.Values{
		"interval": {"1d"}, "period1": {strconv.FormatInt(from.AddDate(0, 0, -1).Unix(), 10)},
		"period2": {strconv.FormatInt(to.AddDate(0, 0, 2).Unix(), 10)},
	}
	u := "https://query1.finance.yahoo.com/v8/finance/chart/" + url.PathEscape(def.Symbol) + "?" + params.Encode()
	body, err := GetBodyOnce(ctx, client, u, nil)
	if err != nil {
		return "", nil, err
	}
	bars, err := parseYahooMarket(body, from, to)
	return "yahoo", bars, err
}

func parseYahooMarket(body []byte, from, to time.Time) ([]IndexDailyBar, error) {
	var resp struct {
		Chart struct {
			Result []struct {
				Meta struct {
					ExchangeZone string `json:"exchangeTimezoneName"`
					Offset       int    `json:"gmtoffset"`
				} `json:"meta"`
				Timestamps []int64 `json:"timestamp"`
				Indicators struct {
					Quote []struct {
						Close []*float64 `json:"close"`
						Open  []*float64 `json:"open"`
						High  []*float64 `json:"high"`
						Low   []*float64 `json:"low"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	if len(resp.Chart.Result) != 1 || len(resp.Chart.Result[0].Indicators.Quote) == 0 {
		return nil, fmt.Errorf("Yahoo 行情无有效结果")
	}
	r := resp.Chart.Result[0]
	zone, err := time.LoadLocation(r.Meta.ExchangeZone)
	if err != nil {
		zone = time.FixedZone("exchange", r.Meta.Offset)
	}
	begin, end := from.Format(time.DateOnly), to.Format(time.DateOnly)
	var out []IndexDailyBar
	q := r.Indicators.Quote[0]
	for i, value := range q.Close {
		if i >= len(r.Timestamps) || value == nil || *value <= 0 {
			continue
		}
		date := time.Unix(r.Timestamps[i], 0).In(zone).Format(time.DateOnly)
		if date >= begin && date <= end {
			price := func(xs []*float64) float64 {
				if i < len(xs) && xs[i] != nil {
					return *xs[i]
				}
				return 0
			}
			out = append(out, IndexDailyBar{Date: date, Close: *value, Open: price(q.Open), High: price(q.High), Low: price(q.Low)})
		}
	}
	return out, nil
}
