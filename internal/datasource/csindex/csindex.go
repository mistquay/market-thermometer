// Package csindex 是中证指数官网数据插件：沪深300 PE(TTM)、收盘价，中证全指成交额。
// perf 接口实测不受东财那样的限流影响，可作为指数收盘价的备用源。
package csindex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/plugin"
)

const Name = "csindex"

func init() {
	plugin.MustRegister(plugin.Manifest{Name: Name, Kind: plugin.KindMetric, Label: "中证指数官网",
		Description: "指数收盘价、市盈率、成交额（perf/index-perf），不受限流影响"})
	ds.Register(Name, func(env ds.Env) (ds.Source, error) {
		now := env.Now
		if now == nil {
			// 测试与部分命令用空的 ds.Env 建 Hub：请求失败走到出错分支时 s.now() 不能是 nil。
			now = time.Now
		}
		return &Source{http: env.HTTP, now: now}, nil
	})
}

type Source struct {
	http *http.Client
	now  func() time.Time
}

func (s *Source) Name() string { return Name }
func (s *Source) Provides() []ds.MetricID {
	return []ds.MetricID{ds.CNHS300PE, ds.CNHS300Close, ds.CNHS300TRClose, ds.CNCSIAllAmount}
}

const perfURL = "https://www.csindex.com.cn/csindex-home/perf/index-perf?indexCode=%s&startDate=%s&endDate=%s"

// FetchPerf 拉取中证官网任意指数在 [from, to] 的每日收盘价、市盈率与成交额。
// 中证官网 index-perf 接口的 endDate 对 000300 / 000985 等指数存在当日边界截断（半开区间），
// 查询时向后多传 1 天，再由调用方按 [from, to] 与 LatestFinalDate 截断。
func FetchPerf(ctx context.Context, client *http.Client, code string, from, to time.Time) ([]Row, error) {
	u := fmt.Sprintf(perfURL, code, from.Format("20060102"), to.AddDate(0, 0, 1).Format("20060102"))
	// 只请求一次：重试与退避由 PerfCache 统一负责，保证每次重试都经过 PaceCSIndex 限速。
	body, err := ds.GetBodyOnce(ctx, client, u, nil)
	if err != nil {
		return nil, fmt.Errorf("csindex perf %s: %w", code, err)
	}
	rows, err := ParsePerf(body)
	if err != nil {
		return nil, err
	}
	toDate := to.Format("2006-01-02")
	filtered := rows[:0]
	for _, r := range rows {
		if r.Date <= toDate {
			filtered = append(filtered, r)
		}
	}
	return filtered, nil
}

func MetricField(m ds.MetricID) (code string, pick func(Row) *float64) {
	switch m {
	case ds.CNHS300PE:
		code, pick = "000300", func(r Row) *float64 { return r.PE }
	case ds.CNHS300Close:
		code, pick = "000300", func(r Row) *float64 { return r.Close }
	case ds.CNHS300TRClose:
		code, pick = "H00300", func(r Row) *float64 { return r.Close }
	case ds.CNCSIAllAmount:
		code, pick = "000985", func(r Row) *float64 {
			if r.TradingValue == nil {
				return nil
			}
			v := *r.TradingValue * 1e8 // 接口单位为亿元
			return &v
		}
	default:
		return "", nil
	}
	return code, pick
}

func (s *Source) Fetch(ctx context.Context, m ds.MetricID, from, to time.Time) ([]ds.Point, error) {
	code, pick := MetricField(m)
	if code == "" {
		return nil, fmt.Errorf("csindex: unsupported metric %s", m)
	}
	rows, err := FetchPerfSegments(ctx, SharedPerfCache(), code, from, to, func(ctx context.Context, from, to time.Time) ([]Row, error) {
		return FetchPerf(ctx, s.http, code, from, to)
	})
	if err != nil {
		// 前面几段已经拿到：带回给调用方先落库，下次从断点续拉。
		if pts := ds.ClipFinal(Points(rows, pick), s.now()); len(pts) > 0 {
			return nil, &ds.PartialFetchError{Source: Name, Points: pts, Err: err}
		}
		return nil, err
	}
	return ds.ClipFinal(Points(rows, pick), s.now()), nil
}

// perfSegmentYears：长区间按这么多年一段分开请求。实测测试机一次拉 2005 年至今的完整历史（约 1.6–1.9MB）
// 要 47–60 秒，单次请求必然超时；分段后每段几秒，失败只重试这一段，成功的段各自缓存。
const perfSegmentYears = 2

// PerfSegments 把 [from, to] 切成首尾相接、互不重叠的若干段（每段不超过 perfSegmentYears 年）。
// 切分只取决于 from 与 to，收盘价与 PE 共用同一起点时命中同一组缓存。
func PerfSegments(from, to time.Time) [][2]time.Time {
	var out [][2]time.Time
	for start := from; !start.After(to); {
		end := start.AddDate(perfSegmentYears, 0, -1)
		if end.After(to) {
			end = to
		}
		out = append(out, [2]time.Time{start, end})
		start = end.AddDate(0, 0, 1)
	}
	return out
}

// FetchPerfSegments 分段拉取 index-perf 并按日期合并。某一段失败时返回错误，同时返回失败前已拿到的各段
// （从 from 起连续），调用方可以先保存这部分；已成功的段也留在缓存里。
func FetchPerfSegments(ctx context.Context, cache *PerfCache, code string, from, to time.Time, fetch func(context.Context, time.Time, time.Time) ([]Row, error)) ([]Row, error) {
	var out []Row
	seen := map[string]bool{}
	for _, seg := range PerfSegments(from, to) {
		rows, err := cache.Fetch(ctx, code, seg[0], seg[1], func(ctx context.Context) ([]Row, error) {
			return fetch(ctx, seg[0], seg[1])
		})
		if err != nil {
			sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
			return out, fmt.Errorf("%s ~ %s：%w", seg[0].Format(time.DateOnly), seg[1].Format(time.DateOnly), err)
		}
		for _, row := range rows {
			if !seen[row.Date] {
				seen[row.Date] = true
				out = append(out, row)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}

// Row 是 index-perf 的一行。字段可能为 null。
type Row struct {
	Date         string   // YYYY-MM-DD
	Close        *float64 `json:"close"`
	PE           *float64 `json:"peg"`          // 实测与 PE(TTM) 接近，口径待核实（见设计文档 §2）
	TradingValue *float64 `json:"tradingValue"` // 亿元
}

// ParsePerf 解析 index-perf 响应，丢弃周末行（接口会返回 20000101 这类非交易日行）。
func ParsePerf(body []byte) ([]Row, error) {
	var r struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
		Data []struct {
			TradeDate string `json:"tradeDate"`
			Row
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("csindex: decode: %w", err)
	}
	if r.Code != "200" {
		return nil, fmt.Errorf("csindex: code %s: %s", r.Code, r.Msg)
	}
	out := make([]Row, 0, len(r.Data))
	for _, x := range r.Data {
		t, err := time.Parse("20060102", x.TradeDate)
		if err != nil {
			return nil, fmt.Errorf("csindex: bad tradeDate %q", x.TradeDate)
		}
		if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		row := x.Row
		row.Date = t.Format("2006-01-02")
		out = append(out, row)
	}
	return out, nil
}

// Points 取出某一字段，跳过空值和非正值。
func Points(rows []Row, pick func(Row) *float64) []ds.Point {
	out := make([]ds.Point, 0, len(rows))
	for _, r := range rows {
		if v := pick(r); v != nil && *v > 0 {
			out = append(out, ds.Point{Date: r.Date, Value: *v})
		}
	}
	return out
}
