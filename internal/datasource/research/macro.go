package research

// 宏观利率快照。参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md：
//   - §11.1 人民银行社会融资规模增量：索引 /diaochatongjisi/116219/116319/index.html →「YYYY年统计数据」→「社会融资规模」专题 →
//     xls/xlsx 附件；表头「月份」单元格定位，数据从其下第 3 行起；月份 2026.01 / 2026.1（Excel 吃掉尾零 = 10 月）；
//     未发布月份整行为空需丢弃；仅支持 2021 年起新版式。本实现只解析 .xlsx（标准库 zip+xml，不引新依赖），旧 .xls 报错降级；
//   - §11.2 国家统计局 PMI：最新发布页 https://www.stats.gov.cn/sj/zxfb/ 找「采购经理指数」条目，正文去标签、去全部空白后正则；
//     大中小型企业三种措辞逐层回退；三个主指标缺失即报错；
//   - §11.3 中债收益率曲线：GET https://yield.chinabond.com.cn/cbweb-pbc-web/pbc/historyQuery?startDate&endDate&gjqx=0&qxId=hzsylqx&locale=cn_ZH，
//     最后一个表格，表头 [曲线名称, 日期, 3月, 6月, 1年, 3年, 5年, 7年, 10年, 30年]，单位 %；
//   - §11.5 LPR：东财数据中心 RPTA_WEB_RATE（TRADE_DATE / LPR1Y / LPR5Y，%），LPR1Y 为空的旧基准利率行剔除。
// 2026-12-06 本机单次探活：四源均 HTTP 200（社融 2026 年附件为 xlsx，PMI 合并句式已不出现、需回退句式）。

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- 社融 ----

// SFMonth 是某月社会融资规模增量（亿元）。
type SFMonth struct {
	Month           string   `json:"month"` // YYYY-MM
	Total           float64  `json:"total"`
	RMBLoans        *float64 `json:"rmbLoans,omitempty"`
	CorporateBonds  *float64 `json:"corporateBonds,omitempty"`
	GovernmentBonds *float64 `json:"governmentBonds,omitempty"`
	Equity          *float64 `json:"equityFinancing,omitempty"`
}

// SocialFinancing 是最新年份已发布月份的社融增量。
type SocialFinancing struct {
	Year      int       `json:"year"`
	Months    []SFMonth `json:"months"`
	SourceURL string    `json:"sourceUrl"`
}

var (
	pbcYearRe  = regexp.MustCompile(`href=["']([^"']+)["'][^>]*>\s*(\d{4})年统计数据\s*</a>`)
	pbcTopicRe = regexp.MustCompile(`href=["']([^"']+)["'][^>]*>\s*社会融资规模\s*</a>`)
	pbcBookRe  = regexp.MustCompile(`href=["']([^"']+\.xlsx?)["']`)
)

func (c *Client) pbcAbs(href string) string {
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href
	}
	return strings.TrimRight(c.URLs.PBCBase, "/") + "/" + strings.TrimLeft(href, "/")
}

// SocialFinancing 走「索引 → 年份页 → 专题页 → xlsx」四跳，任何一级结构变化都报错。
func (c *Client) SocialFinancing(ctx context.Context) (SocialFinancing, error) {
	idx, err := c.do(ctx, c.Macro, "GET", c.pbcAbs("/diaochatongjisi/116219/116319/index.html"), nil, nil)
	if err != nil {
		return SocialFinancing{}, err
	}
	years := pbcYearRe.FindAllStringSubmatch(string(idx), -1)
	if len(years) == 0 {
		return SocialFinancing{}, errors.New("人民银行索引页未找到「XXXX年统计数据」链接，页面结构可能已变")
	}
	target, href := 0, ""
	for _, y := range years {
		if v, _ := strconv.Atoi(y[2]); v > target {
			target, href = v, y[1]
		}
	}
	ypage, err := c.do(ctx, c.Macro, "GET", c.pbcAbs(href), nil, nil)
	if err != nil {
		return SocialFinancing{}, err
	}
	topic := pbcTopicRe.FindStringSubmatch(string(ypage))
	if topic == nil {
		return SocialFinancing{}, fmt.Errorf("%d 年页未找到「社会融资规模」专题链接", target)
	}
	tpage, err := c.do(ctx, c.Macro, "GET", c.pbcAbs(topic[1]), nil, nil)
	if err != nil {
		return SocialFinancing{}, err
	}
	book := pbcBookRe.FindStringSubmatch(string(tpage))
	if book == nil {
		return SocialFinancing{}, fmt.Errorf("%d 年社融专题页未找到 xls/xlsx 附件", target)
	}
	if !strings.HasSuffix(strings.ToLower(book[1]), ".xlsx") {
		return SocialFinancing{}, fmt.Errorf("%d 年社融附件为旧版 .xls，暂不支持解析（需要 .xlsx）", target)
	}
	bookURL := c.pbcAbs(book[1])
	content, err := c.do(ctx, c.Macro, "GET", bookURL, nil, nil)
	if err != nil {
		return SocialFinancing{}, err
	}
	months, err := ParseSocialFinancingXLSX(content, target)
	if err != nil {
		return SocialFinancing{}, err
	}
	return SocialFinancing{Year: target, Months: months, SourceURL: SafeURL(bookURL)}, nil
}

// ParseSocialFinancingXLSX 解析社融增量统计表（第一个工作表）。
func ParseSocialFinancingXLSX(content []byte, year int) ([]SFMonth, error) {
	rows, err := readXLSXFirstSheet(content)
	if err != nil {
		return nil, err
	}
	start := -1
	for i, r := range rows {
		if len(r) > 0 && strings.TrimSpace(strings.ReplaceAll(r[0], " ", " ")) == "月份" {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("%d 年社融表没有独立的「月份」表头（2020 年及更早为旧版式，不支持）", year)
	}
	cell := func(r []string, i int) *float64 {
		if i >= len(r) {
			return nil
		}
		return num(strings.TrimSpace(r[i]))
	}
	var out []SFMonth
	for _, r := range rows[min(start+3, len(rows)):] {
		if len(r) == 0 {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(r[0]), 64)
		if err != nil {
			continue
		}
		y := int(math.Floor(v))
		mo := int(math.Round((v - float64(y)) * 100)) // 2026.1 → 10（Excel 吃掉尾零），2026.01 → 1
		if y != year || mo < 1 || mo > 12 {
			continue
		}
		total := cell(r, 1)
		if total == nil {
			continue // 未发布月份整行为空
		}
		out = append(out, SFMonth{Month: fmt.Sprintf("%d-%02d", y, mo), Total: *total, RMBLoans: cell(r, 2), CorporateBonds: cell(r, 7), GovernmentBonds: cell(r, 8), Equity: cell(r, 9)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("社融表解析后无有效月份（%d 年），格式可能已变", year)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Month < out[j].Month })
	for i := 1; i < len(out); i++ {
		if out[i].Month == out[i-1].Month {
			return nil, fmt.Errorf("社融表月份 %s 重复", out[i].Month)
		}
	}
	return out, nil
}

// readXLSXFirstSheet 用标准库解析 xlsx 第一个工作表为字符串网格（共享字符串 + 内联值，解压设上限）。
func readXLSXFirstSheet(content []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, fmt.Errorf("社融附件不是有效 xlsx: %w", err)
	}
	read := func(name string) ([]byte, error) {
		for _, f := range zr.File {
			if f.Name == name {
				if f.UncompressedSize64 > 32<<20 {
					return nil, fmt.Errorf("xlsx %s 解压后过大", name)
				}
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, 32<<20))
			}
		}
		return nil, nil
	}
	var shared []string
	if data, err := read("xl/sharedStrings.xml"); err != nil {
		return nil, err
	} else if data != nil {
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if err := xml.Unmarshal(data, &sst); err != nil {
			return nil, fmt.Errorf("xlsx 共享字符串损坏: %w", err)
		}
		for _, si := range sst.SI {
			s := si.T
			for _, r := range si.R {
				s += r.T
			}
			shared = append(shared, s)
		}
	}
	data, err := read("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("xlsx 缺少第一个工作表")
	}
	var ws struct {
		Rows []struct {
			Cells []struct {
				Ref  string `xml:"r,attr"`
				Type string `xml:"t,attr"`
				V    string `xml:"v"`
				IS   struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(data, &ws); err != nil {
		return nil, fmt.Errorf("xlsx 工作表损坏: %w", err)
	}
	out := make([][]string, 0, len(ws.Rows))
	for _, row := range ws.Rows {
		var cells []string
		for _, c := range row.Cells {
			col := colIndex(c.Ref)
			if col < 0 || col > 64 {
				continue
			}
			for len(cells) <= col {
				cells = append(cells, "")
			}
			v := c.V
			switch c.Type {
			case "s":
				i, err := strconv.Atoi(v)
				if err != nil || i < 0 || i >= len(shared) {
					return nil, errors.New("xlsx 共享字符串索引越界")
				}
				v = shared[i]
			case "inlineStr":
				v = c.IS.T
			}
			cells[col] = v
		}
		out = append(out, cells)
	}
	return out, nil
}

func colIndex(ref string) int {
	n := 0
	for _, ch := range ref {
		if ch < 'A' || ch > 'Z' {
			break
		}
		n = n*26 + int(ch-'A'+1)
	}
	return n - 1
}

// ---- PMI ----

// PMI 是国家统计局最新一期采购经理指数（%）。
type PMI struct {
	Period           string   `json:"period"` // YYYY-MM
	Title            string   `json:"title"`
	Manufacturing    float64  `json:"manufacturing"`
	NonManufacturing float64  `json:"nonManufacturing"`
	Composite        float64  `json:"composite"`
	Large            *float64 `json:"large,omitempty"`
	Medium           *float64 `json:"medium,omitempty"`
	Small            *float64 `json:"small,omitempty"`
	SourceURL        string   `json:"sourceUrl"`
}

var (
	nbsLinkRe   = regexp.MustCompile(`<a[^>]+href="([^"]+)"[^>]*>\s*([^<]{6,80}?)\s*</a>`)
	scriptRe    = regexp.MustCompile(`(?s)<(script|style)[^>]*>.*?</(script|style)>`)
	allSpaceRe  = regexp.MustCompile(`[\s\x{3000}\x{a0}]+`)
	pmiMfgRe    = regexp.MustCompile(`(?:^|[^非])制造业采购经理指数（PMI）为([\d.]+)%`)
	pmiNonMfgRe = regexp.MustCompile(`非制造业商务活动指数为([\d.]+)%`)
	pmiCompRe   = regexp.MustCompile(`综合PMI产出指数为([\d.]+)%`)
	pmiAllRe    = regexp.MustCompile(`大、中、小型企业PMI分别为([\d.]+)%、([\d.]+)%和([\d.]+)%`)
	pmiMSRe     = regexp.MustCompile(`中、小型企业PMI分别为([\d.]+)%和([\d.]+)%`)
	pmiLargeRe  = regexp.MustCompile(`大型企业PMI为([\d.]+)%`)
	pmiMediumRe = regexp.MustCompile(`(?:^|[^大])中型企业PMI为([\d.]+)%`)
	pmiSmallRe  = regexp.MustCompile(`小型企业PMI为([\d.]+)%`)
	ymRe        = regexp.MustCompile(`(\d{4})年(\d{1,2})月`)
)

// PMI 从统计局最新发布页定位 PMI 新闻稿并解析。
func (c *Client) PMI(ctx context.Context) (PMI, error) {
	idx, err := c.do(ctx, c.Stats, "GET", c.URLs.NBSIndex, nil, nil)
	if err != nil {
		return PMI{}, err
	}
	var href, title string
	for _, m := range nbsLinkRe.FindAllStringSubmatch(string(idx), -1) {
		if strings.Contains(m[2], "采购经理指数") {
			href, title = m[1], m[2]
			break
		}
	}
	if href == "" {
		return PMI{}, errors.New("国家统计局最新发布页未找到「采购经理指数」条目")
	}
	base, _ := url.Parse(c.URLs.NBSIndex)
	ref, err := url.Parse(href)
	if err != nil {
		return PMI{}, err
	}
	articleURL := base.ResolveReference(ref).String()
	page, err := c.do(ctx, c.Stats, "GET", articleURL, nil, nil)
	if err != nil {
		return PMI{}, err
	}
	p, err := ParsePMI(string(page), title)
	if err != nil {
		return PMI{}, err
	}
	p.SourceURL = SafeURL(articleURL)
	return p, nil
}

// ParsePMI 解析 PMI 新闻稿正文。
func ParsePMI(page, title string) (PMI, error) {
	text := scriptRe.ReplaceAllString(page, "")
	text = tagRe.ReplaceAllString(text, "")
	text = allSpaceRe.ReplaceAllString(text, "") // 正文全角括号内带空格，必须整体删空白
	grab := func(re *regexp.Regexp) *float64 {
		if m := re.FindStringSubmatch(text); m != nil {
			return num(m[len(m)-1])
		}
		return nil
	}
	mfg, non, comp := grab(pmiMfgRe), grab(pmiNonMfgRe), grab(pmiCompRe)
	if mfg == nil || non == nil || comp == nil {
		return PMI{}, errors.New("PMI 正文措辞可能已变更，无法解析三个主指标")
	}
	p := PMI{Title: Plain(title, 60), Manufacturing: *mfg, NonManufacturing: *non, Composite: *comp}
	if m := ymRe.FindStringSubmatch(title); m != nil {
		mo, _ := strconv.Atoi(m[2])
		p.Period = fmt.Sprintf("%s-%02d", m[1], mo)
	}
	if m := pmiAllRe.FindStringSubmatch(text); m != nil {
		p.Large, p.Medium, p.Small = num(m[1]), num(m[2]), num(m[3])
		return p, nil
	}
	if m := pmiMSRe.FindStringSubmatch(text); m != nil {
		p.Medium, p.Small = num(m[1]), num(m[2])
	}
	p.Large = grab(pmiLargeRe)
	if p.Medium == nil {
		p.Medium = grab(pmiMediumRe)
	}
	if p.Small == nil {
		p.Small = grab(pmiSmallRe)
	}
	return p, nil
}

// ---- LPR ----

// LPRPoint 是一次 LPR 报价（%）。
type LPRPoint struct {
	Date     string   `json:"date"`
	OneYear  float64  `json:"oneYear"`
	FiveYear *float64 `json:"fiveYear,omitempty"`
}

// LPR 返回最近 n 次报价（倒序）。
func (c *Client) LPR(ctx context.Context, n int) ([]LPRPoint, error) {
	if n <= 0 || n > 24 {
		n = 6
	}
	rows, _, err := c.emData(ctx, "RPTA_WEB_RATE", "", "TRADE_DATE", "-1", "TRADE_DATE,LPR1Y,LPR5Y", n+4)
	if err != nil {
		return nil, err
	}
	var out []LPRPoint
	for _, r := range rows {
		one := num(r["LPR1Y"])
		d := str(r["TRADE_DATE"])
		if one == nil || len(d) < 10 {
			continue // 旧贷款基准利率行
		}
		out = append(out, LPRPoint{Date: d[:10], OneYear: *one, FiveYear: num(r["LPR5Y"])})
		if len(out) == n {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("东财 LPR 报表里没有 LPR 数据")
	}
	return out, nil
}

// ---- 中债国债收益率曲线 ----

// YieldCurve 是某日中债国债收益率曲线（%）。
type YieldCurve struct {
	Date    string             `json:"date"`
	Tenors  []string           `json:"tenors"`
	Yields  map[string]float64 `json:"yields"`
	Prev    string             `json:"prevDate,omitempty"`
	PrevYld map[string]float64 `json:"prevYields,omitempty"`
}

var (
	chinaBondHeader = []string{"曲线名称", "日期", "3月", "6月", "1年", "3年", "5年", "7年", "10年", "30年"}
	chinaBondTenors = []string{"3m", "6m", "1y", "3y", "5y", "7y", "10y", "30y"}
	commentRe       = regexp.MustCompile(`(?s)<!--.*?-->`)
	trRe            = regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`)
	tdRe            = regexp.MustCompile(`(?s)<t[dh][^>]*>(.*?)</t[dh]>`)
	cellClean       = regexp.MustCompile(`(?s)<[^>]+>|\s+`)
)

// TreasuryCurve 取最近两周的中债国债曲线，返回最新一日（及前一交易日对比）。
func (c *Client) TreasuryCurve(ctx context.Context) (YieldCurve, error) {
	end := c.Now().In(shanghai())
	q := url.Values{"startDate": {end.AddDate(0, 0, -14).Format(time.DateOnly)}, "endDate": {end.Format(time.DateOnly)}, "gjqx": {"0"}, "qxId": {"hzsylqx"}, "locale": {"cn_ZH"}}
	body, err := c.do(ctx, c.Bond, "GET", c.URLs.ChinaBond+"?"+q.Encode(), nil, nil)
	if err != nil {
		return YieldCurve{}, err
	}
	return ParseChinaBond(string(body))
}

// ParseChinaBond 解析中债历史查询页（取最后一个表格）。
func ParseChinaBond(page string) (YieldCurve, error) {
	page = commentRe.ReplaceAllString(page, "")
	tables := strings.Split(page, "<table")
	if len(tables) <= 2 {
		return YieldCurve{}, errors.New("中债收益率页面没有数据表格")
	}
	var cells [][]string
	for _, r := range trRe.FindAllStringSubmatch(tables[len(tables)-1], -1) {
		var row []string
		for _, c := range tdRe.FindAllStringSubmatch(r[1], -1) {
			row = append(row, cellClean.ReplaceAllString(c[1], ""))
		}
		cells = append(cells, row)
	}
	if len(cells) == 0 || strings.Join(cells[0], "|") != strings.Join(chinaBondHeader, "|") {
		return YieldCurve{}, errors.New("中债收益率页面表头改变，不能按原列序解析")
	}
	type rec struct {
		date string
		y    map[string]float64
	}
	var rows []rec
	for _, r := range cells[1:] {
		if len(r) != len(chinaBondHeader) {
			return YieldCurve{}, fmt.Errorf("中债收益率行列数不对: %v", r)
		}
		if _, err := time.Parse(time.DateOnly, r[1]); err != nil {
			return YieldCurve{}, fmt.Errorf("中债收益率日期无法识别 %q", r[1])
		}
		y := map[string]float64{}
		for i, t := range chinaBondTenors {
			if v := num(r[2+i]); v != nil {
				y[t] = *v
			}
		}
		rows = append(rows, rec{r[1], y})
	}
	if len(rows) == 0 {
		return YieldCurve{}, errors.New("中债收益率近两周无数据")
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].date > rows[j].date })
	out := YieldCurve{Date: rows[0].date, Tenors: chinaBondTenors, Yields: rows[0].y}
	if len(rows) > 1 {
		out.Prev, out.PrevYld = rows[1].date, rows[1].y
	}
	return out, nil
}
