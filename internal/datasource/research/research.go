// Package research 是按需拉取的投研深度信源（P10-A3）：个股研报与一致预期、互动易 / 上证e互动问答、
// 龙虎榜、宏观利率快照。所有接口规范参考 simonlin1212/a-stock-data (Apache-2.0) SKILL.md 对应章节
// （见各文件头注释），只做纯 HTTP、零 API Key；文本统一转纯文本，外链只放行 http/https。
//
// 本包只负责「抓取 + 解析 + 校验」，缓存、singleflight、超时与降级在 internal/job/research_data.go。
// 东财系请求共用进程级 ds.Eastmoney 限速器（与事件同步共用），其余主机各自串行限速。
package research

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

// URLs 是各信源的端点（测试可替换为 httptest 地址）。
type URLs struct {
	EMReport   string // https://reportapi.eastmoney.com/report/list
	EMData     string // https://datacenter-web.eastmoney.com/api/data/v1/get
	SinaReport string // https://vip.stock.finance.sina.com.cn/q/go.php/vReport_List/kind/search/index.phtml
	IRMBase    string // https://irm.cninfo.com.cn
	SSEBase    string // https://sns.sseinfo.com
	SZSEReport string // https://www.szse.cn/api/report/ShowReport/data
	PBCBase    string // https://www.pbc.gov.cn
	NBSIndex   string // https://www.stats.gov.cn/sj/zxfb/
	ChinaBond  string // https://yield.chinabond.com.cn/cbweb-pbc-web/pbc/historyQuery
}

// DefaultURLs 是生产端点。
func DefaultURLs() URLs {
	return URLs{
		EMReport:   "https://reportapi.eastmoney.com/report/list",
		EMData:     "https://datacenter-web.eastmoney.com/api/data/v1/get",
		SinaReport: "https://vip.stock.finance.sina.com.cn/q/go.php/vReport_List/kind/search/index.phtml",
		IRMBase:    "https://irm.cninfo.com.cn",
		SSEBase:    "https://sns.sseinfo.com",
		SZSEReport: "https://www.szse.cn/api/report/ShowReport/data",
		PBCBase:    "https://www.pbc.gov.cn",
		NBSIndex:   "https://www.stats.gov.cn/sj/zxfb/",
		ChinaBond:  "https://yield.chinabond.com.cn/cbweb-pbc-web/pbc/historyQuery",
	}
}

// Client 聚合各信源。零值不可用，请用 New。
type Client struct {
	HTTP *http.Client
	URLs URLs
	Now  func() time.Time

	EM    *ds.Pacer // 东财（进程级共享）
	Sina  *ds.Pacer
	IRM   *ds.Pacer
	SSE   *ds.Pacer
	SZSE  *ds.Pacer
	Macro *ds.Pacer // 人民银行
	Stats *ds.Pacer // 国家统计局
	Bond  *ds.Pacer // 中债

	sse sseCache
}

func New(c *http.Client) *Client {
	if c == nil {
		c = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{
		HTTP: c, URLs: DefaultURLs(), Now: time.Now, EM: ds.Eastmoney,
		Sina:  &ds.Pacer{Name: "新浪研报", Interval: 6 * time.Second, Cooldown: 10 * time.Minute},
		IRM:   &ds.Pacer{Name: "互动易", Interval: 1200 * time.Millisecond, Cooldown: 10 * time.Minute},
		SSE:   &ds.Pacer{Name: "上证e互动", Interval: 1200 * time.Millisecond, Cooldown: 10 * time.Minute},
		SZSE:  &ds.Pacer{Name: "深交所", Interval: 1200 * time.Millisecond, Cooldown: 10 * time.Minute},
		Macro: &ds.Pacer{Name: "人民银行", Interval: 1200 * time.Millisecond, Cooldown: 10 * time.Minute},
		Stats: &ds.Pacer{Name: "国家统计局", Interval: 1200 * time.Millisecond, Cooldown: 10 * time.Minute},
		Bond:  &ds.Pacer{Name: "中债", Interval: 1200 * time.Millisecond, Cooldown: 10 * time.Minute},
	}
}

// ErrUnsupported 表示该标的不在信源覆盖范围（如北交所问答），属正常降级。
var ErrUnsupported = errors.New("该标的不在信源覆盖范围")

var codeRe = regexp.MustCompile(`^[0-9]{6}$`)

func validCode(code string) error {
	if !codeRe.MatchString(code) {
		return fmt.Errorf("非法代码 %q", code)
	}
	return nil
}

// do 发起一次限速请求（不重试），记录 source health，非 2xx 返回 *ds.HTTPError。
func (c *Client) do(ctx context.Context, p *ds.Pacer, method, rawURL string, body io.Reader, header map[string]string) ([]byte, error) {
	if p != nil {
		if err := p.Wait(ctx); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ds.UserAgent)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	started := time.Now()
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			ds.RecordSourceHealth(rawURL, 0, time.Since(started), true)
		}
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		ds.RecordSourceHealth(rawURL, resp.StatusCode, time.Since(started), true)
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		ds.RecordSourceHealth(rawURL, resp.StatusCode, time.Since(started), true)
		herr := &ds.HTTPError{Status: resp.StatusCode}
		if p != nil {
			p.Observe(herr)
		}
		return nil, herr
	}
	ds.RecordSourceHealth(rawURL, resp.StatusCode, time.Since(started), false)
	return data, nil
}

var (
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRe = regexp.MustCompile(`[\s\x{3000}\x{a0}]+`)
)

// Plain 去 HTML 标签、反转义、压缩空白，并按 maxRunes 截断（≤0 不截断）。
func Plain(s string, maxRunes int) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	if maxRunes > 0 {
		if r := []rune(s); len(r) > maxRunes {
			s = string(r[:maxRunes]) + "…"
		}
	}
	return s
}

// SafeURL 只放行 http/https 绝对地址；协议相对地址（//host/path）按 https 补全。
func SafeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.String()
}

// beijingMinute 把 Unix 毫秒格式化为北京时间 YYYY-MM-DD HH:MM。
func beijingMinute(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).In(ds.Shanghai).Format("2006-01-02 15:04")
}

func shanghai() *time.Location { return ds.Shanghai }
