package research

// 投资者互动问答。参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md：
//   - §10.1 互动易（巨潮，只覆盖深市）：POST https://irm.cninfo.com.cn/newircs/index/queryKeyboardInfo（表单 keyWord=代码）取 secid 作 orgId；
//     再 POST …/newircs/company/question，参数放 query string、body 为空（否则 400）；rows[]：mainContent 提问、attachedContent 回复
//     （null=未回复）、attachedAuthor、pubDate（毫秒）；
//   - §10.3 上证e互动（只覆盖沪市）：公司 uid 在 POST https://sns.sseinfo.com/allcompany.do（code=0,order=2,areaId=0,page）的
//     公司列表里按代码升序分页（每页约 32 家），倍增 + 二分定位并缓存；问答 POST /ajax/userfeeds.do（typeCode=company,type=11 已回复）；
//     时间有「2026年10月21日 17:47」与「昨天 18:22」等相对写法，按北京时间换算，认不出直接报错；
//     只有页面带「暂无 / 暂时没有」提示才算没有问答。北交所两个平台都没有。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
)

// QA 是一条问答（纯文本）。
type QA struct {
	ID           string `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name,omitempty"`
	Question     string `json:"question"`
	Answer       string `json:"answer,omitempty"`
	Answerer     string `json:"answerer,omitempty"`
	QuestionTime string `json:"questionTime,omitempty"` // 北京时间 YYYY-MM-DD HH:MM
	AnswerTime   string `json:"answerTime,omitempty"`
}

// QAResult 是问答查询结果。
type QAResult struct {
	Source string `json:"source"` // cninfo_irm | sse_e
	Items  []QA   `json:"items"`
}

// QA 按交易所路由：深市走互动易，沪市走上证e互动，北交所不支持。
func (c *Client) QA(ctx context.Context, code string, limit int) (QAResult, error) {
	if err := validCode(code); err != nil {
		return QAResult{}, err
	}
	if limit <= 0 || limit > 30 {
		limit = 10
	}
	switch ds.MarketPrefix(code) {
	case "sz":
		items, err := c.irmQA(ctx, code, limit)
		return QAResult{Source: "cninfo_irm", Items: items}, err
	case "sh":
		items, err := c.sseQA(ctx, code, limit)
		return QAResult{Source: "sse_e", Items: items}, err
	}
	return QAResult{}, fmt.Errorf("%w：互动易与上证e互动均不覆盖北交所", ErrUnsupported)
}

func (c *Client) irmQA(ctx context.Context, code string, limit int) ([]QA, error) {
	form := url.Values{"keyWord": {code}}
	body, err := c.do(ctx, c.IRM, "POST", c.URLs.IRMBase+"/newircs/index/queryKeyboardInfo", strings.NewReader(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil {
		return nil, err
	}
	var kb struct {
		Data []struct {
			StockCode string `json:"stockCode"`
			SecID     string `json:"secid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &kb); err != nil {
		return nil, fmt.Errorf("互动易代码检索响应不是 JSON: %w", err)
	}
	org := ""
	for _, d := range kb.Data {
		if d.StockCode == code && d.SecID != "" {
			org = d.SecID
			break
		}
	}
	if org == "" {
		return []QA{}, nil // 互动易查不到该公司
	}
	q := url.Values{"_t": {"1"}, "stockcode": {code}, "orgId": {org}, "pageSize": {strconv.Itoa(limit)}, "pageNum": {"1"}, "keyWord": {""}, "startDay": {""}, "endDay": {""}}
	body, err = c.do(ctx, c.IRM, "POST", c.URLs.IRMBase+"/newircs/company/question?"+q.Encode(), nil, nil)
	if err != nil {
		return nil, err
	}
	return ParseIRM(body, code)
}

// ParseIRM 解析互动易问答列表。
func ParseIRM(body []byte, code string) ([]QA, error) {
	var resp struct {
		Rows  []map[string]any `json:"rows"`
		Total *int             `json:"total"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("互动易问答响应不是 JSON: %w", err)
	}
	if resp.Total == nil {
		return nil, fmt.Errorf("互动易问答响应缺少 total，格式可能已变")
	}
	out := make([]QA, 0, len(resp.Rows))
	for _, r := range resp.Rows {
		if sc := str(r["stockCode"]); sc != code {
			return nil, fmt.Errorf("互动易请求 %s 却返回 %s，结果不可信", code, sc)
		}
		q := QA{ID: str(r["indexId"]), Code: code, Name: Plain(str(r["companyShortName"]), 20), Question: Plain(str(r["mainContent"]), 500),
			Answer: Plain(str(r["attachedContent"]), 800), QuestionTime: beijingMinute(int64(numOr(r["pubDate"])))}
		if q.Answer != "" {
			q.Answerer = Plain(str(r["attachedAuthor"]), 30)
			q.AnswerTime = beijingMinute(int64(numOr(r["attachedPubDate"])))
		}
		if q.Question == "" {
			continue
		}
		out = append(out, q)
	}
	return out, nil
}

func numOr(v any) float64 {
	if p := num(v); p != nil {
		return *p
	}
	return 0
}

// ---- 上证e互动 ----

const sseCompanyEnd = "没有任何上市公司的信息"

type sseCache struct {
	mu    sync.Mutex
	pages map[int][][2]string // 页码 → [(code, uid)]
	uids  map[string]string
	at    time.Time
}

var (
	sseCompanyRe = regexp.MustCompile(`uid=['"]?(\d+)['"]?[^>]*>\s*<img[^>]*company/(\d{6})\.png`)
	sseEmptyRe   = regexp.MustCompile(`class="m_feed_note"[^>]*>[^<]*(暂无|暂时没有)[^<]*<`)
	sseItemSplit = regexp.MustCompile(`<div class="m_feed_item[^"]*" id="item-`)
	sseQuestion  = regexp.MustCompile(`(?s)<div class="m_feed_txt"[^>]*>\s*<a[^>]*>:(.*?)\((\d{6})\)</a>(.*?)</div>`)
	sseFrom      = regexp.MustCompile(`<div class="m_feed_from"[^>]*>\s*<span>([^<]+)</span>`)
	sseAnswerTxt = regexp.MustCompile(`(?s)<div class="m_feed_txt"[^>]*>(.*?)</div>`)
	sseItemID    = regexp.MustCompile(`^(\d+)`)
)

// sseCompanyPage 拉取（并缓存 24 小时）公司列表某一页。budget 为本次定位剩余的请求数上限。
func (c *Client) sseCompanyPage(ctx context.Context, page int, budget *int) ([][2]string, error) {
	c.sse.mu.Lock()
	if c.sse.pages == nil || time.Since(c.sse.at) > 24*time.Hour {
		c.sse.pages, c.sse.uids, c.sse.at = map[int][][2]string{}, map[string]string{}, time.Now()
	}
	if pairs, ok := c.sse.pages[page]; ok {
		c.sse.mu.Unlock()
		return pairs, nil
	}
	c.sse.mu.Unlock()
	if *budget <= 0 {
		return nil, fmt.Errorf("上证e互动公司定位请求数已达上限，稍后重试")
	}
	*budget--
	form := url.Values{"code": {"0"}, "order": {"2"}, "areaId": {"0"}, "page": {strconv.Itoa(page)}}
	body, err := c.do(ctx, c.SSE, "POST", c.URLs.SSEBase+"/allcompany.do", strings.NewReader(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Referer": c.URLs.SSEBase + "/"})
	if err != nil {
		return nil, err
	}
	pairs, err := ParseSSECompanyPage(body, page)
	if err != nil {
		return nil, err
	}
	c.sse.mu.Lock()
	c.sse.pages[page] = pairs
	for _, p := range pairs {
		c.sse.uids[p[0]] = p[1]
	}
	c.sse.mu.Unlock()
	return pairs, nil
}

// ParseSSECompanyPage 解析公司列表页（JSON content 字符串内的 HTML）。
func ParseSSECompanyPage(body []byte, page int) ([][2]string, error) {
	var resp struct {
		Content *string `json:"content"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.Content == nil {
		return nil, fmt.Errorf("上证e互动公司列表第 %d 页的返回结构变了（没有 content 字符串）", page)
	}
	var pairs [][2]string
	for _, m := range sseCompanyRe.FindAllStringSubmatch(*resp.Content, -1) {
		pairs = append(pairs, [2]string{m[2], m[1]})
	}
	if len(pairs) == 0 && (page == 1 || !strings.Contains(*resp.Content, sseCompanyEnd)) {
		return nil, fmt.Errorf("上证e互动公司列表第 %d 页解析出 0 家公司，页面格式可能已变", page)
	}
	return pairs, nil
}

func (c *Client) sseUID(ctx context.Context, code string) (string, error) {
	c.sse.mu.Lock()
	if uid, ok := c.sse.uids[code]; ok && time.Since(c.sse.at) <= 24*time.Hour {
		c.sse.mu.Unlock()
		return uid, nil
	}
	c.sse.mu.Unlock()
	budget := 14
	low, high := 1, 1
	for {
		pairs, err := c.sseCompanyPage(ctx, high, &budget)
		if err != nil {
			return "", err
		}
		if len(pairs) == 0 || pairs[len(pairs)-1][0] >= code {
			break
		}
		low, high = high, high*2
		if high > 512 {
			return "", fmt.Errorf("上证e互动公司列表页数异常")
		}
	}
	for low <= high {
		mid := (low + high) / 2
		pairs, err := c.sseCompanyPage(ctx, mid, &budget)
		if err != nil {
			return "", err
		}
		if len(pairs) == 0 || code < pairs[0][0] {
			high = mid - 1
		} else if code > pairs[len(pairs)-1][0] {
			low = mid + 1
		} else {
			break
		}
	}
	c.sse.mu.Lock()
	uid, ok := c.sse.uids[code]
	c.sse.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("%w：上证e互动没有 %s（不在上交所或已退市）", ErrUnsupported, code)
	}
	return uid, nil
}

func (c *Client) sseQA(ctx context.Context, code string, limit int) ([]QA, error) {
	uid, err := c.sseUID(ctx, code)
	if err != nil {
		return nil, err
	}
	form := url.Values{"typeCode": {"company"}, "type": {"11"}, "pageSize": {strconv.Itoa(limit)}, "uid": {uid}, "page": {"1"}}
	body, err := c.do(ctx, c.SSE, "POST", c.URLs.SSEBase+"/ajax/userfeeds.do", strings.NewReader(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Referer": c.URLs.SSEBase + "/"})
	if err != nil {
		return nil, err
	}
	items, err := ParseSSEFeed(string(body), c.Now())
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Code != code {
			return nil, fmt.Errorf("上证e互动返回了其他公司的问答，uid 映射可能已变")
		}
	}
	return items, nil
}

// ParseSSEFeed 解析上证e互动问答列表 HTML。以回复块 class="m_feed_detail m_qa" 为界切分问题与回复。
func ParseSSEFeed(text string, now time.Time) ([]QA, error) {
	chunks := sseItemSplit.Split(text, -1)
	var out []QA
	for _, chunk := range chunks[1:] {
		id := sseItemID.FindStringSubmatch(chunk)
		if id == nil {
			return nil, fmt.Errorf("上证e互动条目 id 不是数字，页面结构可能已变")
		}
		ask, answerPart, _ := strings.Cut(chunk, `class="m_feed_detail m_qa"`)
		q := sseQuestion.FindStringSubmatch(ask)
		at := sseFrom.FindStringSubmatch(ask)
		if q == nil || at == nil {
			return nil, fmt.Errorf("上证e互动第 %s 条结构改变，无法解析问题或时间", id[1])
		}
		qt, ok := SSETime(at[1], now)
		if !ok {
			return nil, fmt.Errorf("上证e互动第 %s 条的提问时间认不出: %q", id[1], at[1])
		}
		item := QA{ID: id[1], Code: q[2], Name: Plain(q[1], 20), Question: Plain(q[3], 500), QuestionTime: qt}
		if answerPart != "" {
			body := sseAnswerTxt.FindStringSubmatch(answerPart)
			when := sseFrom.FindStringSubmatch(answerPart)
			if body == nil || when == nil {
				return nil, fmt.Errorf("上证e互动第 %s 条有回复块但解析不出回复内容或时间", id[1])
			}
			t, ok := SSETime(when[1], now)
			if !ok {
				return nil, fmt.Errorf("上证e互动第 %s 条的回复时间认不出: %q", id[1], when[1])
			}
			item.Answer, item.AnswerTime = Plain(body[1], 800), t
		}
		out = append(out, item)
	}
	if len(out) == 0 && !sseEmptyRe.MatchString(text) {
		return nil, fmt.Errorf("上证e互动返回的页面既没有问答也没有「暂无」提示，结构可能已变")
	}
	return out, nil
}

var (
	sseAbsTime   = regexp.MustCompile(`(\d{4})\s*[年\-/]\s*(\d{1,2})\s*[月\-/]\s*(\d{1,2})\s*日?\s*(\d{1,2}):(\d{2})`)
	sseDayWord   = regexp.MustCompile(`^(今天|昨天|前天)\s*(\d{1,2}):(\d{2})$`)
	sseMonthDay  = regexp.MustCompile(`^(\d{1,2})-(\d{1,2})\s+(\d{1,2}):(\d{2})$`)
	sseAgo       = regexp.MustCompile(`^(\d+)\s*(秒|分钟|小时|天)前$`)
	sseClockOnly = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
)

// SSETime 把站点时间文案换算成北京时间「YYYY-MM-DD HH:MM」（参考 SKILL §10.3 _sse_time）。
func SSETime(text string, now time.Time) (string, bool) {
	text = strings.TrimSpace(text)
	n := now.In(ds.Shanghai)
	mk := func(y, mo, d, h, mi int) (time.Time, bool) {
		if mo < 1 || mo > 12 || h > 23 || mi > 59 {
			return time.Time{}, false
		}
		t := time.Date(y, time.Month(mo), d, h, mi, 0, 0, ds.Shanghai)
		if t.Day() != d { // 2 月 30 日之类
			return time.Time{}, false
		}
		return t, true
	}
	atoi := func(s string) int { v, _ := strconv.Atoi(s); return v }
	format := func(t time.Time) string { return t.Format("2006-01-02 15:04") }
	if m := sseAbsTime.FindStringSubmatch(text); m != nil {
		t, ok := mk(atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5]))
		return format(t), ok
	}
	if m := sseDayWord.FindStringSubmatch(text); m != nil {
		back := map[string]int{"今天": 0, "昨天": 1, "前天": 2}[m[1]]
		d := n.AddDate(0, 0, -back)
		t, ok := mk(d.Year(), int(d.Month()), d.Day(), atoi(m[2]), atoi(m[3]))
		return format(t), ok
	}
	if m := sseMonthDay.FindStringSubmatch(text); m != nil {
		t, ok := mk(n.Year(), atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]))
		if ok && t.Sub(n) > 24*time.Hour { // 跨年：1 月里看到「12-31」是去年的
			t, ok = mk(n.Year()-1, atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]))
		}
		return format(t), ok
	}
	if m := sseAgo.FindStringSubmatch(text); m != nil {
		v := atoi(m[1])
		unit := map[string]time.Duration{"秒": time.Second, "分钟": time.Minute, "小时": time.Hour, "天": 24 * time.Hour}[m[2]]
		if v > 100000 {
			return "", false
		}
		return format(n.Add(-time.Duration(v) * unit)), true
	}
	if text == "刚刚" || text == "刚才" {
		return format(n), true
	}
	if m := sseClockOnly.FindStringSubmatch(text); m != nil {
		t, ok := mk(n.Year(), int(n.Month()), n.Day(), atoi(m[1]), atoi(m[2]))
		return format(t), ok
	}
	return "", false
}
