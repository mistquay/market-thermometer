package datasource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fallbackTransport func(*http.Request) (*http.Response, error)

func (f fallbackTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b)))}
}

func weekdays(from string, n int) []string {
	d, _ := time.Parse(time.DateOnly, from)
	var out []string
	for ; len(out) < n; d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			out = append(out, d.Format(time.DateOnly))
		}
	}
	return out
}

// fakeTencent 按 fqkline 的语义返回 [from,end] 内最新的至多 limit 根日线（升序）。
func fakeTencent(t *testing.T, days []string, calls *atomic.Int32, failPage int) *http.Client {
	return &http.Client{Transport: fallbackTransport(func(r *http.Request) (*http.Response, error) {
		n := calls.Add(1)
		if int(n) == failPage {
			return &http.Response{StatusCode: http.StatusNotImplemented, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("waf"))}, nil
		}
		parts := strings.Split(r.URL.Query().Get("param"), ",")
		if len(parts) < 5 || parts[1] != "day" {
			t.Errorf("unexpected param %q", r.URL.RawQuery)
		}
		key, from, end := parts[0], parts[2], parts[3]
		var limit int
		fmt.Sscan(parts[4], &limit)
		var rows [][]string
		for _, d := range days {
			if d >= from && d <= end {
				rows = append(rows, []string{d, "1.5", "2.0", "2.5", "1.0", "100"})
			}
		}
		if len(rows) > limit {
			rows = rows[len(rows)-limit:]
		}
		return jsonResponse(map[string]any{"code": 0, "data": map[string]any{key: map[string]any{"day": rows}}}), nil
	})}
}

var afterClose = time.Date(2026, 12, 4, 16, 0, 0, 0, Shanghai)

func TestTencentIndexBarsPaginatesBackwardsAndSorts(t *testing.T) {
	days := weekdays("2022-01-03", 1000)
	var calls atomic.Int32
	from, _ := time.Parse(time.DateOnly, days[100])
	to, _ := time.Parse(time.DateOnly, days[999])
	bars, err := fetchTencentIndexBars(t.Context(), fakeTencent(t, days, &calls, 0), nil, "sh000300", from, to, afterClose)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("pages = %d, want 2 (640 + rest)", calls.Load())
	}
	if len(bars) != 900 || bars[0].Date != days[100] || bars[899].Date != days[999] {
		t.Fatalf("got %d bars %s..%s", len(bars), bars[0].Date, bars[len(bars)-1].Date)
	}
	if !slices.IsSortedFunc(bars, func(a, b IndexDailyBar) int { return strings.Compare(a.Date, b.Date) }) {
		t.Fatal("bars not sorted ascending")
	}
	if b := bars[0]; b.Open != 1.5 || b.Close != 2.0 || b.High != 2.5 || b.Low != 1.0 || !b.HasRange() {
		t.Fatalf("ohlc parse: %+v", b)
	}
}

func TestTencentIndexBarsClipsUnfinishedDayAndBadRows(t *testing.T) {
	client := &http.Client{Transport: fallbackTransport(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(map[string]any{"data": map[string]any{"sz399006": map[string]any{"day": []any{
			[]string{"2026-12-01", "1", "3000", "3010", "2990"},
			[]string{"2026-12-01", "1", "9999", "9999", "9999"}, // 重复日期只取第一条
			[]string{"2026-12-02", "1", "0", "1", "1"},          // 非正收盘丢弃
			[]string{"2026-12-03", "1"},                         // 字段不足丢弃
			[]any{"2026-12-04", "1", "3020"},                    // 无高低价：只有收盘
			[]string{"2026-12-05", "1", "3030", "3040", "3020"}, // 晚于最新收盘日
		}}}}), nil
	})}
	from := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	bars, err := fetchTencentIndexBars(t.Context(), client, nil, "sz399006", from, to, afterClose)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 2 || bars[0].Date != "2026-12-01" || bars[0].Close != 3000 || bars[1].Date != "2026-12-04" || bars[1].High != 0 || bars[1].HasRange() {
		t.Fatalf("bars = %+v", bars)
	}
}

func TestTencentIndexBarsErrorHandling(t *testing.T) {
	days := weekdays("2022-01-03", 1000)
	from, _ := time.Parse(time.DateOnly, days[0])
	to, _ := time.Parse(time.DateOnly, days[999])
	var calls atomic.Int32
	if _, err := fetchTencentIndexBars(t.Context(), fakeTencent(t, days, &calls, 1), nil, "sh000300", from, to, afterClose); err == nil {
		t.Fatal("first page failure must be an error")
	}
	// 第二页失败时保留已取得的最近 640 根，不整体报错。
	calls.Store(0)
	bars, err := fetchTencentIndexBars(t.Context(), fakeTencent(t, days, &calls, 2), nil, "sh000300", from, to, afterClose)
	if err != nil || len(bars) != 640 || bars[639].Date != days[999] {
		t.Fatalf("partial result: %d bars, %v", len(bars), err)
	}
	// 响应里没有该代码：视为无数据。
	empty := &http.Client{Transport: fallbackTransport(func(*http.Request) (*http.Response, error) {
		return jsonResponse(map[string]any{"data": map[string]any{}}), nil
	})}
	if bars, err := fetchTencentIndexBars(t.Context(), empty, nil, "sh000300", from, to, afterClose); err != nil || len(bars) != 0 {
		t.Fatalf("missing key: %v %v", bars, err)
	}
}

func TestIndexMarketPrefix(t *testing.T) {
	for code, want := range map[string]string{"000300": "sh", "399001": "sz", "399006": "sz", "000852": "sh", "399999": "sz", "000016": "sh"} {
		if got := indexMarketPrefix(code); got != want {
			t.Errorf("indexMarketPrefix(%s)=%s want %s", code, got, want)
		}
	}
}

func stubIndexSources(t *testing.T, tencent, tdx func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error)) {
	t.Helper()
	oldTencent, oldTDX := fetchIndexTencent, fetchIndexTDX
	fetchIndexTencent, fetchIndexTDX = tencent, tdx
	t.Cleanup(func() { fetchIndexTencent, fetchIndexTDX = oldTencent, oldTDX })
}

func TestIndexDailyFallbackOrder(t *testing.T) {
	bar := []IndexDailyBar{{Date: "2026-12-04", Close: 1}}
	var order []string
	ok := func(name string) func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error) {
		return func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error) {
			order = append(order, name)
			return bar, nil
		}
	}
	fail := func(name string) func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error) {
		return func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error) {
			order = append(order, name)
			return nil, errors.New(name + " down")
		}
	}
	empty := func(name string) func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error) {
		return func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error) {
			order = append(order, name)
			return nil, nil
		}
	}
	now := afterClose
	for _, tc := range []struct {
		name          string
		tencent, tdx  func(context.Context, string, time.Time, time.Time, time.Time) ([]IndexDailyBar, error)
		needAmount    bool
		wantSource    string
		wantOrder     string
		wantErrSubstr string
	}{
		{"tencent first", ok("tencent"), ok("tdx"), false, "tencent", "tencent", ""},
		{"tencent fails", fail("tencent"), ok("tdx"), false, "tdx", "tencent,tdx", ""},
		{"tencent empty", empty("tencent"), ok("tdx"), false, "tdx", "tencent,tdx", ""},
		{"both fail", fail("tencent"), fail("tdx"), false, "", "tencent,tdx", "tencent down"},
		{"amount only tdx", ok("tencent"), ok("tdx"), true, "tdx", "tdx", ""},
		{"amount tdx fails", ok("tencent"), fail("tdx"), true, "", "tdx", "无可用成交额备用源"},
	} {
		order = nil
		stubIndexSources(t, tc.tencent, tc.tdx)
		src, bars, err := FetchIndexDailyFallback(t.Context(), "000300", tc.needAmount, now.AddDate(0, 0, -5), now, now)
		if strings.Join(order, ",") != tc.wantOrder || src != tc.wantSource {
			t.Errorf("%s: order=%v source=%q", tc.name, order, src)
		}
		if tc.wantErrSubstr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErrSubstr) || bars != nil {
				t.Errorf("%s: err=%v bars=%v", tc.name, err, bars)
			}
		} else if err != nil || len(bars) != 1 {
			t.Errorf("%s: err=%v bars=%v", tc.name, err, bars)
		}
	}
}

func TestPaceCSIndexSpacesRequests(t *testing.T) {
	if err := PaceCSIndex(t.Context()); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	if err := PaceCSIndex(t.Context()); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(began); waited < 400*time.Millisecond {
		t.Fatalf("second request waited only %v", waited)
	}
	// 排队中的请求可被取消。
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := PaceCSIndex(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled pacing: %v", err)
	}
}

// M9：指数备用源的翻页错误即使被吞掉（返回部分结果），也要触发共享熔断；熔断期内不再请求。
func TestTencentIndexBarsTripsSharedGate(t *testing.T) {
	days := weekdays("2022-01-03", 1000)
	from, _ := time.Parse(time.DateOnly, days[0])
	to, _ := time.Parse(time.DateOnly, days[999])
	gate := &Pacer{Name: "腾讯", Cooldown: time.Minute}
	var calls atomic.Int32
	bars, err := fetchTencentIndexBars(t.Context(), fakeTencent(t, days, &calls, 2), gate, "sh000300", from, to, afterClose)
	if err != nil || len(bars) != 640 {
		t.Fatalf("partial result: %d bars, %v", len(bars), err)
	}
	calls.Store(0)
	if _, err := fetchTencentIndexBars(t.Context(), fakeTencent(t, days, &calls, 0), gate, "sh000300", from, to, afterClose); err == nil {
		t.Fatal("want fast failure while the shared gate is cooling down")
	}
	if calls.Load() != 0 {
		t.Fatalf("requests during cooldown: %d", calls.Load())
	}
}

// 腾讯个股源把 ds.TencentKline 熔断后，FetchIndexDailyTencent 不发请求直接失败。
func TestFetchIndexDailyTencentHonorsTencentKline(t *testing.T) {
	TencentKline.Observe(&HTTPError{Status: 501})
	t.Cleanup(func() {
		TencentKline.mu.Lock()
		TencentKline.blockedUntil = time.Time{}
		TencentKline.mu.Unlock()
	})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := FetchIndexDailyTencent(ctx, "000300", afterClose.AddDate(0, -1, 0), afterClose, afterClose)
	if err == nil || !strings.Contains(err.Error(), "暂停请求") {
		t.Fatalf("want cooldown error without network, got %v", err)
	}
}

// M9：429 与 IsBlocked 口径一致，GetBody 不重试（重试只会延长封禁）；5xx 仍然重试。
func TestGetBodyDoesNotRetry429(t *testing.T) {
	var calls atomic.Int32
	client := &http.Client{Transport: fallbackTransport(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("slow down"))}, nil
	})}
	_, err := GetBody(t.Context(), client, "https://example.invalid/x", nil)
	if !IsBlocked(err) {
		t.Fatalf("want blocked error, got %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("429 retried: %d requests", calls.Load())
	}
}

func TestNilPacerIsNoop(t *testing.T) {
	var p *Pacer
	if err := p.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.Observe(&HTTPError{Status: 429})
}
