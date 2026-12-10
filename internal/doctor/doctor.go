// Package doctor 实现 mt doctor 的报告模型、上游探测调度与输出（表格 / JSON）。
//
// 约束：
//   - 探测只读、每个上游一次轻量请求，经各数据源原有的请求路径与共享限速器（沿用其重试策略：
//     中证走 GetBody，网络错误与 5xx 最多重试 2 次；东财、腾讯、深交所、通达信不重试）；
//   - 输出里不得出现任何密钥或代理凭据：代理只输出 scheme://host:port，错误只输出归类后的短说明，
//     其中的 URL 一律替换掉（代理连接失败时，net/http 的错误文本里可能带有完整代理地址）。
package doctor

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	ds "market-thermometer/internal/datasource"
)

// Status 是单项检查结论。只有 fail 让 mt doctor 以非零退出码结束。
type Status string

const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
	Skip Status = "skip"
)

// Label 是表格里显示的中文状态。
func (s Status) Label() string {
	switch s {
	case OK:
		return "正常"
	case Warn:
		return "注意"
	case Fail:
		return "失败"
	case Skip:
		return "跳过"
	}
	return string(s)
}

// 检查分组。
const (
	GroupStorage  = "存储"
	GroupConfig   = "配置"
	GroupUpstream = "上游"
	GroupHistory  = "历史"
)

// Check 是报告中的一行。
type Check struct {
	Group     string `json:"group"`
	Name      string `json:"name"`
	Host      string `json:"host,omitempty"`
	Status    Status `json:"status"`
	LatencyMs int64  `json:"latencyMs,omitempty"`
	Detail    string `json:"detail"`
}

// Report 是 mt doctor 的完整结果。
type Report struct {
	Version     string            `json:"version"`
	Engine      string            `json:"engine"`
	DataDir     string            `json:"dataDir"`
	GeneratedAt time.Time         `json:"generatedAt"`
	Healthy     bool              `json:"healthy"`
	Failures    int               `json:"failures"`
	Warnings    int               `json:"warnings"`
	Checks      []Check           `json:"checks"`
	History     []ds.SourceHealth `json:"history"` // mt.db source_health 的库内累计统计
}

// Add 追加一行检查。
func (r *Report) Add(c Check) { r.Checks = append(r.Checks, c) }

// Finish 汇总结论：没有 fail 即为健康（warn 只提示，不影响退出码）。
func (r *Report) Finish() {
	r.Failures, r.Warnings = 0, 0
	for _, c := range r.Checks {
		switch c.Status {
		case Fail:
			r.Failures++
		case Warn:
			r.Warnings++
		}
	}
	r.Healthy = r.Failures == 0
	if r.History == nil {
		r.History = []ds.SourceHealth{}
	}
	if r.Checks == nil {
		r.Checks = []Check{}
	}
}

// ExitCode 全部健康为 0，否则为 1。
func (r *Report) ExitCode() int {
	if r.Healthy {
		return 0
	}
	return 1
}

// Probe 是对一个上游的一次轻量只读探测。Run 返回简短说明（如“返回 7 根日线”）；
// 返回 WarnError 表示上游可达但结果可疑（如空数据），记为 warn。
type Probe struct {
	Name string // 显示名，如“东财 datacenter”
	Host string // 与 source_health 中的主机名一致，用来关联库内历史
	Run  func(ctx context.Context) (string, error)
}

// WarnError 让探测结果记为 warn 而非 fail。
type WarnError struct{ Msg string }

func (e *WarnError) Error() string { return e.Msg }

// Warnf 构造 WarnError。
func Warnf(format string, args ...any) error { return &WarnError{Msg: fmt.Sprintf(format, args...)} }

// RunProbes 并发执行探测（每个上游各一次、各自超时），按输入顺序返回结果，并附上库内历史摘要。
// 不同上游走不同主机与各自的共享限速器，并发不会让同一上游超频。
func RunProbes(ctx context.Context, probes []Probe, timeout time.Duration, history []ds.SourceHealth) []Check {
	out := make([]Check, len(probes))
	var wg sync.WaitGroup
	for i, p := range probes {
		wg.Go(func() {
			pctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			started := time.Now()
			detail, err := runProbe(pctx, p)
			c := Check{Group: GroupUpstream, Name: p.Name, Host: p.Host, LatencyMs: time.Since(started).Milliseconds()}
			var warn *WarnError
			switch {
			case err == nil:
				c.Status, c.Detail = OK, detail
			case errors.As(err, &warn):
				c.Status, c.Detail = Warn, SafeText(warn.Msg)
			default:
				c.Status, c.Detail = Fail, ErrorSummary(err)
			}
			if h := HistorySummary(history, p.Host); h != "" {
				c.Detail = joinDetail(c.Detail, h)
			}
			out[i] = c
		})
	}
	wg.Wait()
	return out
}

func runProbe(ctx context.Context, p Probe) (detail string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("探测异常：%v", r)
		}
	}()
	if p.Run == nil {
		return "", errors.New("未实现")
	}
	return p.Run(ctx)
}

// SkippedProbes 把探测列为“跳过”（-offline）。
func SkippedProbes(probes []Probe, reason string, history []ds.SourceHealth) []Check {
	out := make([]Check, 0, len(probes))
	for _, p := range probes {
		c := Check{Group: GroupUpstream, Name: p.Name, Host: p.Host, Status: Skip, Detail: reason}
		if h := HistorySummary(history, p.Host); h != "" {
			c.Detail = joinDetail(c.Detail, h)
		}
		out = append(out, c)
	}
	return out
}

func joinDetail(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " · " + b
}

// HistorySummary 给出某主机在库内的累计成功率与最近一次状态；没有记录时返回空串。
func HistorySummary(history []ds.SourceHealth, host string) string {
	if host == "" {
		return ""
	}
	for _, h := range history {
		if h.Host != host || h.Requests == 0 {
			continue
		}
		return fmt.Sprintf("库内 %.1f%%/%d 次，最近 %s %s", float64(h.Successes)*100/float64(h.Requests), h.Requests, statusText(h.LastStatus), h.LastAt.In(ds.Shanghai).Format("01-02 15:04"))
	}
	return ""
}

func statusText(code int) string {
	if code == 0 {
		return "网络错误"
	}
	return fmt.Sprintf("%d", code)
}

// HistoryCheck 汇总未被探测覆盖、但库内最近一次请求失败的上游（只提示，不影响退出码）。
func HistoryCheck(history []ds.SourceHealth, probed []Probe) Check {
	covered := map[string]bool{}
	for _, p := range probed {
		covered[p.Host] = true
	}
	var bad []string
	total := 0
	for _, h := range history {
		if covered[h.Host] {
			continue
		}
		total++
		if !h.Healthy() {
			bad = append(bad, fmt.Sprintf("%s(%s)", h.Host, statusText(h.LastStatus)))
		}
	}
	c := Check{Group: GroupHistory, Name: "其他上游（库内）"}
	switch {
	case total == 0:
		c.Status, c.Detail = OK, "库内暂无其他上游记录"
	case len(bad) == 0:
		c.Status, c.Detail = OK, fmt.Sprintf("%d 个上游最近一次请求均成功", total)
	default:
		c.Status = Warn
		shown := bad
		if len(shown) > 6 {
			shown = append(slices.Clone(shown[:6]), fmt.Sprintf("等 %d 个", len(bad)))
		}
		c.Detail = fmt.Sprintf("%d/%d 个上游最近一次请求失败：%s", len(bad), total, strings.Join(shown, "、"))
	}
	return c
}

// ---- 脱敏 ----

var urlPattern = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"'<>]+`)

// userinfoPattern 兜底去掉不带 scheme 的 user:pass@host 片段。
var userinfoPattern = regexp.MustCompile(`[^\s/@:"']+:[^\s/@"']+@`)

// SafeText 去掉文本中的 URL 与 user:pass@ 片段并截断，用于输出任何来自错误或上游的文本。
func SafeText(s string) string {
	s = urlPattern.ReplaceAllString(s, "<url>")
	s = userinfoPattern.ReplaceAllString(s, "<redacted>@")
	s = strings.Join(strings.Fields(s), " ")
	const maxRunes = 120
	if utf8.RuneCountInString(s) > maxRunes {
		s = string([]rune(s)[:maxRunes]) + "…"
	}
	return s
}

// ErrorSummary 把探测错误归类成一句不含 URL、凭据的短说明。
func ErrorSummary(err error) string {
	if err == nil {
		return ""
	}
	var (
		he      *ds.HTTPError
		dnsErr  *net.DNSError
		opErr   *net.OpError
		certErr *tls.CertificateVerificationError
		netErr  net.Error
	)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "超时"
	case errors.Is(err, context.Canceled):
		return "已取消"
	case errors.As(err, &he):
		if ds.IsBlocked(err) {
			return fmt.Sprintf("HTTP %d（疑似限流或封禁）", he.Status)
		}
		return fmt.Sprintf("HTTP %d", he.Status)
	case errors.As(err, &dnsErr):
		return "DNS 解析失败"
	case errors.As(err, &certErr):
		return "TLS 证书校验失败"
	case errors.As(err, &opErr):
		if opErr.Op == "proxyconnect" {
			return "代理连接失败"
		}
		if opErr.Timeout() {
			return "连接超时"
		}
		return "网络连接失败（" + opErr.Op + "）"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "超时"
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return "请求失败：" + SafeText(ue.Err.Error())
	}
	return SafeText(err.Error())
}

// ProxySummary 只输出代理的 scheme://host[:port]；带凭据时注明“凭据已隐藏”，绝不输出用户名或口令。
func ProxySummary(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme == "" {
		return "", errors.New("代理地址格式不正确")
	}
	s := u.Scheme + "://" + u.Host
	if u.User != nil {
		s += "（含凭据，已隐藏）"
	}
	return s, nil
}

// ---- 输出 ----

// WriteJSON 输出缩进 JSON（stdout 只有 JSON，日志走 stderr）。
func WriteJSON(w io.Writer, r *Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// WriteTable 输出人读表格：每个检查（每个上游）一行，最后一行是结论与退出码。
func WriteTable(w io.Writer, r *Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "mt doctor %s · 分析引擎 %s · 数据目录 %s · %s\n\n", r.Version, r.Engine, r.DataDir, r.GeneratedAt.In(ds.Shanghai).Format("2006-01-02 15:04:05"))
	header := []string{"类别", "检查项", "状态", "耗时", "说明"}
	rows := [][]string{header}
	for _, c := range r.Checks {
		latency := ""
		if c.LatencyMs > 0 && c.Status != Skip {
			latency = fmt.Sprintf("%dms", c.LatencyMs)
		}
		rows = append(rows, []string{c.Group, c.Name, c.Status.Label(), latency, c.Detail})
	}
	widths := make([]int, len(header)-1) // 最后一列不补齐
	for _, row := range rows {
		for i := range widths {
			widths[i] = max(widths[i], displayWidth(row[i]))
		}
	}
	for _, row := range rows {
		for i := range widths {
			b.WriteString(row[i])
			b.WriteString(strings.Repeat(" ", widths[i]-displayWidth(row[i])+2))
		}
		b.WriteString(row[len(row)-1])
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if r.Healthy {
		fmt.Fprintf(&b, "结论：全部健康（%d 项注意）· 退出码 0\n", r.Warnings)
	} else {
		fmt.Fprintf(&b, "结论：%d 项失败、%d 项注意 · 退出码 1\n", r.Failures, r.Warnings)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// displayWidth 估算终端显示宽度：CJK 与全角字符按 2 列计。
func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
			r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE4F, r >= 0xFF00 && r <= 0xFF60, r >= 0xFFE0 && r <= 0xFFE6:
			n += 2
		default:
			n++
		}
	}
	return n
}
