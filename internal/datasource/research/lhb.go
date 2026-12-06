package research

// 龙虎榜。参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md：
//   - §3.5 / §3.9 东财数据中心 RPT_DAILYBILLBOARD_DETAILSNEW（TRADE_DATE 区间 + 可选 SECURITY_CODE；
//     EXPLANATION 上榜原因、BILLBOARD_NET_AMT / BUY / SELL 元、CHANGE_RATE %、TURNOVERRATE %、CLOSE_PRICE）；
//     code=9201「返回数据为空」视为确实没有；
//   - 「备用源速查」深交所官方 GET https://www.szse.cn/api/report/ShowReport/data?SHOWTYPE=JSON&CATALOGID=1842_xxpl&TABKEY=tab1&txtStart=&txtEnd=
//     （只覆盖深市；每页 10 条，本实现只取第 1 页并标注 partial；2026-12-06 实测 plyy 为偏离值百分比而非原因文本）。
//     上交所备胎只有全文文本，不解析。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// LHBRecord 是一条龙虎榜上榜记录（金额单位：元）。
type LHBRecord struct {
	Date      string   `json:"date"`
	Code      string   `json:"code"`
	Name      string   `json:"name,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Close     *float64 `json:"close,omitempty"`
	ChangePct *float64 `json:"changePct,omitempty"`
	NetBuy    *float64 `json:"netBuy,omitempty"`
	Buy       *float64 `json:"buy,omitempty"`
	Sell      *float64 `json:"sell,omitempty"`
	Turnover  *float64 `json:"turnoverPct,omitempty"`
	Deal      *float64 `json:"dealAmount,omitempty"` // 深交所官方：成交金额（万元）
	Deviation string   `json:"deviation,omitempty"`  // 深交所官方：偏离值
}

// MarketLHB 是某交易日全市场龙虎榜。
type MarketLHB struct {
	Date    string      `json:"date"`
	Source  string      `json:"source"` // eastmoney | szse
	Partial bool        `json:"partial"`
	Total   int         `json:"total"`
	Note    string      `json:"note,omitempty"`
	Items   []LHBRecord `json:"items"`
}

// emData 东财数据中心单页查询（共享 ds.Eastmoney 限速）。返回 rows、count；9201 → 空。
func (c *Client) emData(ctx context.Context, report, filter, sortCols, sortTypes, columns string, pageSize int) ([]map[string]any, int, error) {
	q := url.Values{"reportName": {report}, "columns": {columns}, "filter": {filter}, "pageNumber": {"1"}, "pageSize": {strconv.Itoa(pageSize)},
		"sortColumns": {sortCols}, "sortTypes": {sortTypes}, "source": {"WEB"}, "client": {"WEB"}}
	body, err := c.do(ctx, c.EM, "GET", c.URLs.EMData+"?"+q.Encode(), nil, nil)
	if err != nil {
		return nil, 0, err
	}
	return parseEMData(body, report)
}

func parseEMData(body []byte, report string) ([]map[string]any, int, error) {
	var resp struct {
		Code    *int   `json:"code"`
		Message string `json:"message"`
		Result  *struct {
			Count *int             `json:"count"`
			Data  []map[string]any `json:"data"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, 0, fmt.Errorf("东财 %s 返回的不是 JSON", report)
	}
	if resp.Code != nil && *resp.Code == 9201 {
		return nil, 0, nil
	}
	if resp.Code == nil || *resp.Code != 0 || resp.Result == nil || resp.Result.Count == nil {
		return nil, 0, fmt.Errorf("东财 %s 返回错误: %v %s", report, resp.Code, resp.Message)
	}
	return resp.Result.Data, *resp.Result.Count, nil
}

func lhbFromEM(r map[string]any) LHBRecord {
	d := str(r["TRADE_DATE"])
	if len(d) >= 10 {
		d = d[:10]
	}
	return LHBRecord{Date: d, Code: str(r["SECURITY_CODE"]), Name: Plain(str(r["SECURITY_NAME_ABBR"]), 20), Reason: Plain(str(r["EXPLANATION"]), 120),
		Close: num(r["CLOSE_PRICE"]), ChangePct: num(r["CHANGE_RATE"]), NetBuy: num(r["BILLBOARD_NET_AMT"]), Buy: num(r["BILLBOARD_BUY_AMT"]),
		Sell: num(r["BILLBOARD_SELL_AMT"]), Turnover: num(r["TURNOVERRATE"])}
}

// StockLHB 返回个股近 days 天上榜记录（东财），按日期倒序。
func (c *Client) StockLHB(ctx context.Context, code string, days int) ([]LHBRecord, error) {
	if err := validCode(code); err != nil {
		return nil, err
	}
	if days <= 0 || days > 365 {
		days = 90
	}
	now := c.Now().In(shanghai())
	filter := fmt.Sprintf(`(TRADE_DATE>='%s')(TRADE_DATE<='%s')(SECURITY_CODE="%s")`, now.AddDate(0, 0, -days).Format(time.DateOnly), now.Format(time.DateOnly), code)
	rows, _, err := c.emData(ctx, "RPT_DAILYBILLBOARD_DETAILSNEW", filter, "TRADE_DATE", "-1", "ALL", 50)
	if err != nil {
		return nil, err
	}
	out := make([]LHBRecord, 0, len(rows))
	for _, r := range rows {
		rec := lhbFromEM(r)
		if rec.Code != code {
			return nil, fmt.Errorf("东财龙虎榜请求 %s 却返回 %s，结果不可信", code, rec.Code)
		}
		out = append(out, rec)
	}
	return out, nil
}

// MarketLHBOn 返回 date（YYYY-MM-DD）全市场龙虎榜：东财为主（按净买入倒序，至多 500 条），
// 东财失败时降级深交所官方第 1 页（仅深市、partial）。当日确实没有数据返回 Total=0。
func (c *Client) MarketLHBOn(ctx context.Context, date string) (MarketLHB, error) {
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return MarketLHB{}, fmt.Errorf("日期须为 YYYY-MM-DD：%q", date)
	}
	filter := fmt.Sprintf(`(TRADE_DATE>='%s')(TRADE_DATE<='%s')`, date, date)
	rows, count, err := c.emData(ctx, "RPT_DAILYBILLBOARD_DETAILSNEW", filter, "BILLBOARD_NET_AMT", "-1", "ALL", 500)
	if err == nil {
		res := MarketLHB{Date: date, Source: "eastmoney", Total: count, Items: make([]LHBRecord, 0, len(rows))}
		for _, r := range rows {
			rec := lhbFromEM(r)
			if rec.Date != date {
				return MarketLHB{}, fmt.Errorf("东财龙虎榜请求 %s 却返回 %s，结果不可信", date, rec.Date)
			}
			res.Items = append(res.Items, rec)
		}
		if count > len(rows) {
			res.Partial, res.Note = true, fmt.Sprintf("共 %d 条，仅返回净买入前 %d 条", count, len(rows))
		}
		return res, nil
	}
	emErr := err
	res, err := c.szseLHB(ctx, date)
	if err != nil {
		return MarketLHB{}, fmt.Errorf("东财龙虎榜失败（%v），深交所官方备胎也失败：%w", emErr, err)
	}
	return res, nil
}

func (c *Client) szseLHB(ctx context.Context, date string) (MarketLHB, error) {
	q := url.Values{"SHOWTYPE": {"JSON"}, "CATALOGID": {"1842_xxpl"}, "TABKEY": {"tab1"}, "txtStart": {date}, "txtEnd": {date}, "random": {"0.9"}}
	body, err := c.do(ctx, c.SZSE, "GET", c.URLs.SZSEReport+"?"+q.Encode(), nil, map[string]string{"Referer": "https://www.szse.cn/disclosure/supervision/dealinfo/index.html"})
	if err != nil {
		return MarketLHB{}, err
	}
	return ParseSZSELHB(body, date)
}

// ParseSZSELHB 解析深交所官方龙虎榜第 1 页。
func ParseSZSELHB(body []byte, date string) (MarketLHB, error) {
	var tabs []struct {
		Metadata struct {
			RecordCount *int `json:"recordcount"`
		} `json:"metadata"`
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &tabs); err != nil || len(tabs) == 0 || tabs[0].Metadata.RecordCount == nil {
		return MarketLHB{}, fmt.Errorf("深交所龙虎榜响应结构改变")
	}
	res := MarketLHB{Date: date, Source: "szse", Partial: true, Total: *tabs[0].Metadata.RecordCount, Items: []LHBRecord{}}
	for _, r := range tabs[0].Data {
		rec := LHBRecord{Date: str(r["dqrq"]), Code: str(r["zqdm"]), Name: Plain(str(r["zqjc"]), 20), Deal: num(r["cjje"]), Deviation: Plain(str(r["plyy"]), 20)}
		if rec.Date != date || validCode(rec.Code) != nil {
			return MarketLHB{}, fmt.Errorf("深交所龙虎榜返回了异常行（%s %s）", rec.Date, rec.Code)
		}
		res.Items = append(res.Items, rec)
	}
	res.Note = fmt.Sprintf("东财不可用，已降级深交所官方（仅深市，共 %d 条，返回第 1 页 %d 条；不含沪市与买卖净额）", res.Total, len(res.Items))
	return res, nil
}
