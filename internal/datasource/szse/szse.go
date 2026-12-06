// Package szse 是深交所官方交易日历客户端（P10-A1）。
//
// 接口规范参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md §12「trading_calendar(year, month)」：
//
//	GET https://www.szse.cn/api/report/exchange/onepersistenthour/monthList?month=YYYY-M
//	响应 {"data":[{"jyrq":"2026-12-01","jybz":"1","zrxh":3}, ...]}，jybz=1 交易日、0 休市。
//
// 约束（与参考实现一致）：逐日返回官方标志，不靠工作日推断；未发布月份（data 为空）不当作全月休市；
// 缺日、重复、越月或 jybz 不是 0/1 一律报错，调用方据此拒写，不破坏已有日历。
// 2026-12-05 本机单次探活：month=2026-12 返回 HTTP 200、31 天完整。
package szse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	ds "market-thermometer/internal/datasource"
)

const monthListURL = "https://www.szse.cn/api/report/exchange/onepersistenthour/monthList"

// ErrNotPublished 表示深交所尚未发布该月日历（data 为空），属正常情况，不能推断为休市。
var ErrNotPublished = errors.New("深交所尚未发布该月交易日历")

// Day 是某自然日的官方交易标志。
type Day struct {
	Date string `json:"date"` // YYYY-MM-DD
	Open bool   `json:"open"`
}

// Client 拉取深交所月度交易日历。
type Client struct {
	HTTP    *http.Client
	BaseURL string // 测试可替换
}

func New(c *http.Client) *Client {
	if c == nil {
		c = &http.Client{Timeout: 40 * time.Second}
	}
	return &Client{HTTP: c, BaseURL: monthListURL}
}

// Month 拉取 year 年 month 月的完整日历；校验通过才返回。
func (c *Client) Month(ctx context.Context, year, month int) ([]Day, error) {
	if year < 1990 || year > 2100 || month < 1 || month > 12 {
		return nil, fmt.Errorf("szse: 非法年月 %d-%d", year, month)
	}
	base := c.BaseURL
	if base == "" {
		base = monthListURL
	}
	// 参考实现原样传 "YYYY-M"（月份不补零）。
	u := base + "?month=" + url.QueryEscape(fmt.Sprintf("%d-%d", year, month))
	body, err := ds.GetBodyOnce(ctx, c.HTTP, u, map[string]string{"Referer": base, "Accept": "application/json"})
	if err != nil {
		return nil, fmt.Errorf("szse 日历 %d-%02d: %w", year, month, err)
	}
	return ParseMonth(body, year, month)
}

// ParseMonth 解析并严格校验一个自然月的日历响应。
func ParseMonth(body []byte, year, month int) ([]Day, error) {
	var resp struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("szse: 响应不是 JSON（可能是错误页）: %w", err)
	}
	var rows []struct {
		Date json.RawMessage `json:"jyrq"`
		Flag json.RawMessage `json:"jybz"`
	}
	if len(resp.Data) == 0 || string(resp.Data) == "null" {
		return nil, ErrNotPublished
	}
	if err := json.Unmarshal(resp.Data, &rows); err != nil {
		return nil, fmt.Errorf("szse: data 不是对象列表，格式可能已变: %w", err)
	}
	if len(rows) == 0 {
		return nil, ErrNotPublished
	}
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	days := first.AddDate(0, 1, -1).Day()
	seen := make(map[string]bool, days)
	out := make([]Day, 0, days)
	for _, r := range rows {
		var date string
		if err := json.Unmarshal(r.Date, &date); err != nil || date == "" {
			return nil, fmt.Errorf("szse: 日期字段异常 %s", r.Date)
		}
		d, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return nil, fmt.Errorf("szse: 无法识别日期 %q", date)
		}
		if d.Year() != year || int(d.Month()) != month {
			return nil, fmt.Errorf("szse: 返回了月份外的日期 %s，日历月份错位", date)
		}
		if seen[date] {
			return nil, fmt.Errorf("szse: 日期 %s 重复", date)
		}
		seen[date] = true
		var flag string
		if err := json.Unmarshal(r.Flag, &flag); err != nil {
			// 兼容数字写法，但只认 0/1
			var n json.Number
			if json.Unmarshal(r.Flag, &n) != nil {
				return nil, fmt.Errorf("szse: %s 交易标志异常 %s", date, r.Flag)
			}
			flag = n.String()
		}
		if flag != "0" && flag != "1" {
			return nil, fmt.Errorf("szse: %s 交易标志未知 %q", date, flag)
		}
		out = append(out, Day{Date: date, Open: flag == "1"})
	}
	if len(out) != days {
		return nil, fmt.Errorf("szse: %d-%02d 应有 %d 天，实际 %d 天，日历不完整", year, month, days, len(out))
	}
	return out, nil
}
