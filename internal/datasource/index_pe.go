package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"
)

// HS300PEFallbackSource 用沪深300当日成分的流通市值和滚动市盈率估算指数 PE。
const HS300PEFallbackSource = "eastmoney_constituents"

const hs300ConstituentsURL = "https://push2.eastmoney.com/api/qt/clist/get?pn=%d&pz=100&po=0&np=1&fltt=2&invt=2&fid=f12&fs=b:BK0500&fields=f12,f21,f115,f124"

// FetchHS300PEFallback 获取最近一个已收盘交易日的估算值。当前成分不用于历史回填。
func FetchHS300PEFallback(ctx context.Context, from, to, now time.Time) ([]Point, error) {
	return fetchHS300PEFallback(ctx, indexFallbackHTTP, hs300ConstituentsURL, from, to, now, time.Second)
}

type valuationNumber float64

func (v *valuationNumber) UnmarshalJSON(raw []byte) error {
	n, err := strconv.ParseFloat(string(raw), 64)
	if err == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
		*v = valuationNumber(n)
	}
	return nil // 东财用 "-" 标记空项，按缺失处理。
}

func fetchHS300PEFallback(ctx context.Context, client *http.Client, endpoint string, from, to, now time.Time, pace time.Duration) ([]Point, error) {
	latest := LatestFinalDate(now)
	if to.Format(time.DateOnly) < latest {
		return nil, fmt.Errorf("东财成分估值仅支持最近已收盘交易日")
	}
	type constituent struct {
		Code string          `json:"f12"`
		MV   valuationNumber `json:"f21"`
		PE   valuationNumber `json:"f115"`
		Time valuationNumber `json:"f124"`
	}
	quotes := make(map[string]constituent, 300)
	var quoteDate string
	pages := 1
	for page := 1; page <= pages; page++ {
		if page > 1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(pace):
			}
		}
		body, err := GetBodyOnce(ctx, client, fmt.Sprintf(endpoint, page), nil)
		if err != nil {
			return nil, err
		}
		var response struct {
			Code int `json:"rc"`
			Data struct {
				Total int           `json:"total"`
				Rows  []constituent `json:"diff"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, fmt.Errorf("东财成分报价格式：%w", err)
		}
		if response.Code != 0 || response.Data.Total < 290 || response.Data.Total > 310 || len(response.Data.Rows) == 0 {
			return nil, fmt.Errorf("东财沪深300成分列表不完整")
		}
		if page == 1 {
			pages = min(4, (response.Data.Total+99)/100)
		}
		for _, row := range response.Data.Rows {
			if row.Code == "" {
				continue
			}
			quotes[row.Code] = row
			if row.Time > 0 {
				date := time.Unix(int64(row.Time), 0).In(Shanghai).Format(time.DateOnly)
				quoteDate = max(quoteDate, date)
			}
		}
	}
	if quoteDate < from.Format(time.DateOnly) || quoteDate > latest || len(quotes) < 290 {
		return nil, fmt.Errorf("东财沪深300成分报价日期或覆盖率不满足要求")
	}
	var total, covered, earnings float64
	var count int
	for _, row := range quotes {
		cap := float64(row.MV)
		if cap <= 0 {
			continue
		}
		total += cap
		ts := time.Unix(int64(row.Time), 0).In(Shanghai)
		if ts.Format(time.DateOnly) != quoteDate || ts.Hour() < 15 || row.PE == 0 {
			continue
		}
		covered += cap
		earnings += cap / float64(row.PE)
		count++
	}
	if count < 270 || covered < 0.9*total || earnings <= 0 {
		return nil, fmt.Errorf("东财沪深300至少需要 90%% 成分和流通市值具备当日有效估值")
	}
	return []Point{{Date: quoteDate, Value: covered / earnings}}, nil
}
