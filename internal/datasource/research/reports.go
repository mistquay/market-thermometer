package research

// 个股研报与一致预期。
// 参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md：
//   - §2.1 东财研报 GET https://reportapi.eastmoney.com/report/list（code 只认纯 6 位、qType=0、Referer https://data.eastmoney.com/），
//     字段 title / publishDate / orgSName / infoCode（PDF https://pdf.dfcfw.com/pdf/H3_{infoCode}_1.pdf）/ emRatingName /
//     predictThisYearEps / predictNextYearEps / predictNextTwoYearEps；
//   - §2.4 新浪研报（第二来源）GET …/vReport_List/kind/search/index.phtml?symbol=&t1=all&p=1，GBK 页面、表格 tb_01，
//     无评级与 EPS；连续请求会返回假的「没有找到相关内容」空页，因此只在东财失败时调用一次，空页按「不可判定」处理。
// 一致预期由东财研报的 EPS 预测本地聚合（近 180 天、每家机构取最新一篇，按发布年份对齐「今年 / 明年 / 后年」）。

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Report 是一篇研报（纯文本）。
type Report struct {
	Date   string     `json:"date"`
	Title  string     `json:"title"`
	Org    string     `json:"org"`
	Rating string     `json:"rating,omitempty"`
	Type   string     `json:"type,omitempty"`
	Author string     `json:"author,omitempty"`
	URL    string     `json:"url,omitempty"`
	EPS    []*float64 `json:"eps,omitempty"` // [发布年, 次年, 后年]
}

// ConsensusYear 是某一年度的机构一致预期 EPS。
type ConsensusYear struct {
	Year int     `json:"year"`
	EPS  float64 `json:"eps"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Orgs int     `json:"orgs"`
}

// Consensus 是近 180 天按机构去重后的一致预期。
type Consensus struct {
	WindowDays int             `json:"windowDays"`
	Orgs       int             `json:"orgs"`
	Years      []ConsensusYear `json:"years"`
	Caution    bool            `json:"caution"` // 覆盖机构 < 3，结论需谨慎
}

// ReportsResult 是研报查询结果。
type ReportsResult struct {
	Source    string     `json:"source"` // eastmoney | sina
	Items     []Report   `json:"items"`
	Consensus *Consensus `json:"consensus,omitempty"`
	Note      string     `json:"note,omitempty"`
}

// Reports 查询个股研报：东财为主，失败时降级新浪一次。
func (c *Client) Reports(ctx context.Context, code string, limit int) (ReportsResult, error) {
	if err := validCode(code); err != nil {
		return ReportsResult{}, err
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	items, err := c.emReports(ctx, code)
	if err == nil {
		res := ReportsResult{Source: "eastmoney", Consensus: consensus(items, c.Now(), 180)}
		if len(items) > limit {
			items = items[:limit]
		}
		res.Items = items
		return res, nil
	}
	emErr := err
	sina, empty, err := c.sinaReports(ctx, code)
	if err != nil {
		return ReportsResult{}, fmt.Errorf("东财研报失败（%v），新浪备胎也失败：%w", emErr, err)
	}
	res := ReportsResult{Source: "sina", Note: "东财研报不可用，已降级新浪研报（无评级与 EPS 预测，不计算一致预期）"}
	if empty {
		res.Note += "；新浪返回空页（可能是限频假空页，无法判定是否确无研报）"
	}
	if len(sina) > limit {
		sina = sina[:limit]
	}
	res.Items = sina
	return res, nil
}

func (c *Client) emReports(ctx context.Context, code string) ([]Report, error) {
	now := c.Now().In(shanghai())
	q := url.Values{
		"industryCode": {"*"}, "pageSize": {"50"}, "industry": {"*"}, "rating": {"*"}, "ratingChange": {"*"},
		"beginTime": {now.AddDate(-2, 0, 0).Format(time.DateOnly)}, "endTime": {now.AddDate(1, 0, 0).Format(time.DateOnly)},
		"pageNo": {"1"}, "fields": {""}, "qType": {"0"}, "orgCode": {""}, "code": {code}, "rcode": {""},
		"p": {"1"}, "pageNum": {"1"}, "pageNumber": {"1"},
	}
	body, err := c.do(ctx, c.EM, "GET", c.URLs.EMReport+"?"+q.Encode(), nil, map[string]string{"Referer": "https://data.eastmoney.com/"})
	if err != nil {
		return nil, err
	}
	return ParseEMReports(body, code)
}

// ParseEMReports 解析东财研报列表；data 缺失视为接口改版，空列表视为确无研报覆盖。
func ParseEMReports(body []byte, code string) ([]Report, error) {
	var resp struct {
		Hits *int             `json:"hits"`
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("东财研报响应不是 JSON: %w", err)
	}
	if resp.Hits == nil {
		return nil, fmt.Errorf("东财研报响应缺少 hits，格式可能已变")
	}
	out := make([]Report, 0, len(resp.Data))
	for _, r := range resp.Data {
		if sc := str(r["stockCode"]); sc != "" && sc != code {
			return nil, fmt.Errorf("东财研报请求 %s 却返回 %s，结果不可信", code, sc)
		}
		date := str(r["publishDate"])
		if len(date) < 10 {
			continue
		}
		rep := Report{Date: date[:10], Title: Plain(str(r["title"]), 120), Org: Plain(str(r["orgSName"]), 40), Rating: Plain(str(r["emRatingName"]), 20)}
		if rep.Title == "" {
			continue
		}
		if info := str(r["infoCode"]); infoCodeRe.MatchString(info) {
			rep.URL = SafeURL("https://pdf.dfcfw.com/pdf/H3_" + info + "_1.pdf")
		}
		rep.EPS = []*float64{num(r["predictThisYearEps"]), num(r["predictNextYearEps"]), num(r["predictNextTwoYearEps"])}
		out = append(out, rep)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out, nil
}

func consensus(items []Report, now time.Time, windowDays int) *Consensus {
	cut := now.In(shanghai()).AddDate(0, 0, -windowDays).Format(time.DateOnly)
	seen := map[string]bool{}
	byYear := map[int][]float64{}
	orgs := 0
	for _, it := range items { // items 已按日期倒序：每家机构取最新一篇
		if it.Date < cut || it.Org == "" || seen[it.Org] {
			continue
		}
		year, err := strconv.Atoi(it.Date[:4])
		if err != nil {
			continue
		}
		used := false
		for k, v := range it.EPS {
			if v != nil && !math.IsNaN(*v) {
				byYear[year+k] = append(byYear[year+k], *v)
				used = true
			}
		}
		if used {
			seen[it.Org] = true
			orgs++
		}
	}
	if orgs == 0 {
		return nil
	}
	res := &Consensus{WindowDays: windowDays, Orgs: orgs, Caution: orgs < 3}
	years := make([]int, 0, len(byYear))
	for y := range byYear {
		years = append(years, y)
	}
	sort.Ints(years)
	for _, y := range years {
		vs := byYear[y]
		cy := ConsensusYear{Year: y, Orgs: len(vs), Min: vs[0], Max: vs[0]}
		s := 0.0
		for _, v := range vs {
			s += v
			cy.Min, cy.Max = math.Min(cy.Min, v), math.Max(cy.Max, v)
		}
		cy.EPS = math.Round(s/float64(len(vs))*10000) / 10000
		res.Years = append(res.Years, cy)
	}
	return res
}

var (
	infoCodeRe     = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	sinaRowRe      = regexp.MustCompile(`(?s)<tr>\s*<td>\d+</td>\s*<td class="tal f14">\s*<a[^>]*?title="([^"]*)"[^>]*?href="([^"]*?/rptid/(\d+)/[^"]*)"[^>]*>.*?</a>\s*</td>\s*<td>([^<]*)</td>\s*<td>([^<]*)</td>\s*<td>(.*?)</td>\s*<td>(.*?)</td>\s*</tr>`)
	sinaNumberedRe = regexp.MustCompile(`<tr>\s*<td>\d+</td>`)
)

func (c *Client) sinaReports(ctx context.Context, code string) ([]Report, bool, error) {
	q := url.Values{"symbol": {code}, "t1": {"all"}, "p": {"1"}}
	body, err := c.do(ctx, c.Sina, "GET", c.URLs.SinaReport+"?"+q.Encode(), nil, map[string]string{"Referer": "https://finance.sina.com.cn/"})
	if err != nil {
		return nil, false, err
	}
	return ParseSinaReports(body)
}

// ParseSinaReports 解析新浪研报页（GBK）。返回 empty=true 表示页面提示「没有找到相关内容」。
func ParseSinaReports(body []byte) ([]Report, bool, error) {
	text, err := simplifiedchinese.GBK.NewDecoder().Bytes(body)
	if err != nil {
		return nil, false, fmt.Errorf("新浪研报页面不是 GBK: %w", err)
	}
	page := string(text)
	empty := strings.Contains(page, "没有找到相关内容")
	if !strings.Contains(page, "tb_01") || !strings.Contains(page, "研究员") {
		if empty {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("新浪研报页面结构改变（找不到研报表格）")
	}
	var out []Report
	for _, m := range sinaRowRe.FindAllStringSubmatch(page, -1) {
		date := strings.TrimSpace(m[5])
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return nil, false, fmt.Errorf("新浪研报日期无法识别 %q", date)
		}
		out = append(out, Report{Date: date, Title: Plain(m[1], 120), Type: Plain(m[4], 20), Org: Plain(m[6], 40), Author: Plain(m[7], 40), URL: SafeURL(m[2])})
	}
	if n := len(sinaNumberedRe.FindAllString(page, -1)); n != len(out) || (len(out) == 0 && !empty) {
		return nil, false, fmt.Errorf("新浪研报表格有 %d 行带序号、解析出 %d 条，行结构可能已变", n, len(out))
	}
	return out, empty && len(out) == 0, nil
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

func num(v any) *float64 {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case string:
		x = strings.ReplaceAll(strings.TrimSpace(x), ",", "")
		if x == "" || x == "-" || x == "--" {
			return nil
		}
		var err error
		if f, err = strconv.ParseFloat(x, 64); err != nil {
			return nil
		}
	default:
		return nil
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}
