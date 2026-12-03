package news

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
)

type Source struct {
	name     string
	endpoint string
	client   *http.Client
	interval time.Duration
	headers  http.Header
	mu       sync.Mutex
	last     time.Time
}

func NewBuiltin(client *http.Client) []ds.NewsSource {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	common := http.Header{"User-Agent": []string{"Mozilla/5.0"}, "Accept": []string{"application/json"}}
	return []ds.NewsSource{
		&Source{name: "eastmoney_101", endpoint: "https://np-weblist.eastmoney.com/comm/web/getFastNewsList?biz=web_724&client=web&fastColumn=101&sortEnd=0&pageSize=20&req_trace=00000000000000000000000000000001", client: client, interval: 20 * time.Second, headers: common},
		&Source{name: "eastmoney_102", endpoint: "https://np-weblist.eastmoney.com/comm/web/getFastNewsList?biz=web_724&client=web&fastColumn=102&sortEnd=0&pageSize=20&req_trace=00000000000000000000000000000001", client: client, interval: 20 * time.Second, headers: common},
		&Source{name: "sina_724", endpoint: "https://zhibo.sina.com.cn/api/zhibo/feed?zhibo_id=152", client: client, interval: 20 * time.Second, headers: common},
		&Source{name: "wallstreetcn", endpoint: "https://api-one-wscn.awtmt.com/apiv1/content/lives?channel=global-channel", client: client, interval: 20 * time.Second, headers: common},
		&Source{name: "ths_724", endpoint: "https://news.10jqka.com.cn/tapp/news/push/stock/", client: client, interval: 20 * time.Second, headers: common},
		&Source{name: "eastmoney_notice", endpoint: "https://np-anotice-stock.eastmoney.com/api/security/ann?sr=-1&page_size=50&page_index=1&ann_type=A&client_source=web&f_node=0&s_node=0", client: client, interval: 90 * time.Second, headers: common},
		&Source{name: "okx_announce", endpoint: "https://www.okx.com/api/v5/support/announcements?locale=zh-CN&page=1&limit=20", client: client, interval: 60 * time.Second, headers: common},
		&Source{name: "coindesk_rss", endpoint: "https://www.coindesk.com/arc/outboundfeeds/rss/", client: client, interval: 60 * time.Second, headers: http.Header{"User-Agent": []string{"Mozilla/5.0"}, "Accept": []string{"application/rss+xml,application/xml"}}},
		&Source{name: "cointelegraph_rss", endpoint: "https://cointelegraph.com/rss", client: client, interval: 60 * time.Second, headers: http.Header{"User-Agent": []string{"Mozilla/5.0"}, "Accept": []string{"application/rss+xml,application/xml"}}},
	}
}

func (s *Source) Name() string { return s.name }

func (s *Source) Fetch(ctx context.Context, cursor string) ([]ds.NewsItem, string, error) {
	s.mu.Lock()
	wait := s.interval - time.Since(s.last)
	s.mu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, cursor, ctx.Err()
		case <-timer.C:
		}
	}
	u, err := url.Parse(s.endpoint)
	if err != nil {
		return nil, cursor, err
	}
	if cursor != "" && (s.name == "eastmoney_101" || s.name == "eastmoney_102") {
		q := u.Query()
		q.Set("sortEnd", cursor)
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, cursor, err
	}
	for k, values := range s.headers {
		for _, v := range values {
			req.Header.Add(k, v)
		}
	}
	resp, err := s.client.Do(req)
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	if err != nil {
		return nil, cursor, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, cursor, fmt.Errorf("news source %s: HTTP %d", s.name, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, cursor, err
	}
	if strings.HasSuffix(s.name, "_rss") {
		return parseRSS(s.name, body)
	}
	items, next, err := parseJSON(s.name, body)
	return items, next, err
}

func parseJSON(source string, body []byte) ([]ds.NewsItem, string, error) {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, "", err
	}
	items := []ds.NewsItem{}
	seen := map[string]bool{}
	var next string
	walkMaps(root, func(m map[string]any) {
		if source == "eastmoney_101" || source == "eastmoney_102" {
			if v, ok := m["sortEnd"].(string); ok && v != "" {
				next = v
			}
		}
		id := stringValue(m, "id", "code", "art_code", "objectID", "seq", "guid")
		title := stringValue(m, "title", "title_ch", "subject", "rich_text", "content_text")
		if title == "" {
			return
		}
		content := stringValue(m, "summary", "digest", "content_text", "content", "rich_text", "short")
		if source == "jin10" && boolValue(m, "lock") && content == "" {
			return
		}
		if id == "" {
			id = title
		}
		id = source + ":" + id
		if seen[id] {
			return
		}
		seen[id] = true
		item := ds.NewsItem{ID: id, Source: source, Title: cleanText(title), Content: cleanText(content), URL: safeURL(stringValue(m, "url", "link", "docurl")), TS: parseTimestamp(stringValue(m, "showTime", "create_time", "ctime", "pTime", "businessPTime", "notice_date", "time")), Market: marketForSource(source), FirstSeen: time.Now().UnixMilli()}
		item.Codes = extractCodes(m)
		if item.TS == 0 {
			item.TS = item.FirstSeen
		}
		if source == "eastmoney_notice" || source == "okx_announce" {
			item.Tags = []string{"announcement"}
		}
		items = append(items, item)
	})
	return items, next, nil
}

type rssDoc struct {
	Items []struct {
		GUID        string `xml:"guid"`
		Title       string `xml:"title"`
		Description string `xml:"description"`
		Link        string `xml:"link"`
		PubDate     string `xml:"pubDate"`
	} `xml:"channel>item"`
}

func parseRSS(source string, body []byte) ([]ds.NewsItem, string, error) {
	var doc rssDoc
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, "", err
	}
	out := make([]ds.NewsItem, 0, len(doc.Items))
	for _, it := range doc.Items {
		id := it.GUID
		if id == "" {
			id = it.Link
		}
		ts := time.Now().UnixMilli()
		if t, e := time.Parse(time.RFC1123Z, it.PubDate); e == nil {
			ts = t.UnixMilli()
		}
		out = append(out, ds.NewsItem{ID: source + ":" + id, Source: source, TS: ts, Title: cleanText(it.Title), Content: cleanText(it.Description), URL: safeURL(it.Link), Market: "crypto", FirstSeen: time.Now().UnixMilli()})
	}
	return out, "", nil
}

func walkMaps(v any, fn func(map[string]any)) {
	switch x := v.(type) {
	case map[string]any:
		fn(x)
		for _, v := range x {
			walkMaps(v, fn)
		}
	case []any:
		for _, v := range x {
			walkMaps(v, fn)
		}
	}
}
func stringValue(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case string:
				if x != "" {
					return x
				}
			case float64:
				return strconv.FormatInt(int64(x), 10)
			}
		}
	}
	return ""
}
func boolValue(m map[string]any, k string) bool { v, ok := m[k].(bool); return ok && v }
func parseTimestamp(v string) int64 {
	if v == "" {
		return 0
	}
	if n, e := strconv.ParseInt(v, 10, 64); e == nil {
		if n < 1e12 {
			return n * 1000
		}
		return n
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00", time.RFC1123Z} {
		if t, e := time.Parse(layout, v); e == nil {
			return t.UnixMilli()
		}
	}
	return 0
}
func marketForSource(source string) string {
	if strings.Contains(source, "okx") || strings.HasSuffix(source, "_rss") {
		return "crypto"
	}
	if source == "wallstreetcn" {
		return "global"
	}
	return "cn"
}

var codePattern = regexp.MustCompile(`(?i)(?:^|[^0-9])([0367]\.?[0-9]{6})(?:$|[^0-9])`)

func extractCodes(m map[string]any) []string {
	out := []string{}
	add := func(raw string) {
		for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
			part = strings.TrimSpace(part)
			if len(part) == 6 && allDigits(part) {
				out = append(out, normalizeCode(part, ""))
			} else if strings.Contains(part, ".") {
				p := strings.SplitN(part, ".", 2)
				if len(p) == 2 {
					out = append(out, normalizeCode(p[1], p[0]))
				}
			}
		}
	}
	for _, k := range []string{"stockList", "stock_code", "codes"} {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case string:
				add(x)
			case []any:
				for _, z := range x {
					if s, ok := z.(string); ok {
						add(s)
					}
				}
			}
		}
	}
	for _, k := range []string{"content", "summary", "digest", "rich_text", "title"} {
		if s, ok := m[k].(string); ok {
			for _, match := range codePattern.FindAllStringSubmatch(s, -1) {
				add(match[1])
			}
		}
	}
	return unique(out)
}
func normalizeCode(code, prefix string) string {
	if len(code) != 6 {
		return ""
	}
	switch prefix {
	case "1":
		return "sh" + code
	case "0":
		return "sz" + code
	case "2":
		return "bj" + code
	}
	if strings.HasPrefix(code, "6") {
		return "sh" + code
	}
	if strings.HasPrefix(code, "8") {
		return "bj" + code
	}
	return "sz" + code
}
func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
func unique(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
func safeURL(s string) string {
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return ""
}
func cleanText(s string) string {
	s = html.UnescapeString(s)
	s = regexp.MustCompile(`<[^>]*>`).ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}
