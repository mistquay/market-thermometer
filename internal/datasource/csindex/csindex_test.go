package csindex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestParsePerf(t *testing.T) {
	body := `{"code":"200","msg":"Success","data":[
		{"tradeDate":"20000101","indexCode":"000300","close":1000,"peg":13.0,"tradingValue":1},
		{"tradeDate":"20110629","indexCode":"000300","close":3000,"peg":null,"tradingValue":null},
		{"tradeDate":"20261124","indexCode":"000300","close":3963.82,"peg":13.06,"tradingValue":5068.66}]}`
	rows, err := ParsePerf([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	// 20000101 是周六（非交易日），应丢弃
	if len(rows) != 2 || rows[1].Date != "2026-11-24" {
		t.Fatalf("rows %+v", rows)
	}
	pe := Points(rows, func(r Row) *float64 { return r.PE })
	if len(pe) != 1 || pe[0].Value != 13.06 { // 2011-06-29 PE 为空，跳过
		t.Fatalf("pe %+v", pe)
	}
	cl := Points(rows, func(r Row) *float64 { return r.Close })
	if len(cl) != 2 || cl[0].Date != "2011-06-29" {
		t.Fatalf("close %+v", cl)
	}
}

func TestParsePerfError(t *testing.T) {
	if _, err := ParsePerf([]byte(`{"code":"500","msg":"服务器异常","data":null}`)); err == nil {
		t.Fatal("want error")
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchCloseAndPESharePerfRequest(t *testing.T) {
	var calls atomic.Int32
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if req.URL.Query().Get("endDate") != "20261201" {
			return nil, fmt.Errorf("wrong endDate: %s", req.URL.Query().Get("endDate"))
		}
		time.Sleep(30 * time.Millisecond)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"code":"200","data":[{"tradeDate":"20261130","close":4114.32,"peg":13.37},{"tradeDate":"20261201","close":5000,"peg":14}]}`))}, nil
	})}
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	s := &Source{http: client, now: func() time.Time { return now }}
	var wg sync.WaitGroup
	for _, metric := range []struct {
		id    ds.MetricID
		value float64
	}{{ds.CNHS300Close, 4114.32}, {ds.CNHS300PE, 13.37}} {
		wg.Go(func() {
			pts, err := s.Fetch(t.Context(), metric.id, now.AddDate(0, 0, -2), now)
			if err != nil || len(pts) != 1 || pts[0].Value != metric.value {
				t.Errorf("%s: %v, %v", metric.id, pts, err)
			}
		})
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("upstream requests: %d", n)
	}
}

func TestPerfCacheDoesNotKeep403(t *testing.T) {
	var cache PerfCache
	now := time.Now()
	_, err := cache.Fetch(t.Context(), "000300", now, now, func(context.Context) ([]Row, error) {
		return nil, &ds.HTTPError{Status: 403}
	})
	if !ds.IsBlocked(err) {
		t.Fatalf("expected first request to be rejected: %v", err)
	}
	rows, err := cache.Fetch(t.Context(), "000300", now, now, func(context.Context) ([]Row, error) {
		return []Row{{Date: now.Format(time.DateOnly), Close: new(100.0)}}, nil
	})
	if err != nil || len(rows) != 1 {
		t.Fatalf("retry: %v %v", rows, err)
	}
}

// 估值雷达与外部插件通过 SharedPerfCache 预热的结果，内置指标源直接复用，不再请求官网。
func TestSourceUsesSharedPerfCache(t *testing.T) {
	if SharedPerfCache() != SharedPerfCache() {
		t.Fatal("shared cache is not a single instance")
	}
	from := time.Date(2025, 3, 3, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 4)
	if _, err := SharedPerfCache().Fetch(t.Context(), "000300", from, to, func(context.Context) ([]Row, error) {
		return []Row{{Date: "2025-03-05", Close: new(5800.0), PE: new(25.0)}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, fmt.Errorf("unexpected upstream request")
	})}
	s := &Source{http: client, now: func() time.Time { return to.AddDate(0, 0, 1) }}
	pts, err := s.Fetch(t.Context(), ds.CNHS300PE, from, to)
	if err != nil || len(pts) != 1 || pts[0].Value != 25 || calls.Load() != 0 {
		t.Fatalf("shared cache miss: %v %v calls=%d", pts, err, calls.Load())
	}
}

// V3：临时失败（5xx、超时）按退避重试，每次重试都经过限速；403 立即返回、不重试也不入缓存。
func TestPerfCacheRetriesTransientFailures(t *testing.T) {
	cache := PerfCache{backoff: []time.Duration{0, 0, 0}}
	now := time.Now()
	calls := 0
	rows, err := cache.Fetch(t.Context(), "000300", now, now, func(context.Context) ([]Row, error) {
		calls++
		if calls < 3 {
			return nil, &ds.HTTPError{Status: 502}
		}
		return []Row{{Date: now.Format(time.DateOnly), Close: new(100.0)}}, nil
	})
	if err != nil || len(rows) != 1 || calls != 3 {
		t.Fatalf("rows=%v err=%v calls=%d", rows, err, calls)
	}

	blocked := PerfCache{backoff: []time.Duration{0, 0, 0}}
	calls = 0
	if _, err := blocked.Fetch(t.Context(), "000300", now, now, func(context.Context) ([]Row, error) {
		calls++
		return nil, &ds.HTTPError{Status: 403}
	}); !ds.IsBlocked(err) || calls != 1 {
		t.Fatalf("403 must not be retried: err=%v calls=%d", err, calls)
	}

	failing := PerfCache{backoff: []time.Duration{0, 0}}
	calls = 0
	if _, err := failing.Fetch(t.Context(), "000300", now, now, func(context.Context) ([]Row, error) {
		calls++
		return nil, context.DeadlineExceeded
	}); err == nil || calls != 2 {
		t.Fatalf("persistent timeout: err=%v calls=%d", err, calls)
	}
	rows, err = failing.Fetch(t.Context(), "000300", now, now, func(context.Context) ([]Row, error) {
		return []Row{{Date: now.Format(time.DateOnly), Close: new(101.0)}}, nil
	})
	if err != nil || len(rows) != 1 || *rows[0].Close != 101 {
		t.Fatalf("failures must not be cached: %v %v", rows, err)
	}
}

func TestRetryablePerf(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{&ds.HTTPError{Status: 403}, false},
		{&ds.HTTPError{Status: 429}, false},
		{&ds.HTTPError{Status: 404}, false},
		{&ds.HTTPError{Status: 503}, true},
		{fmt.Errorf("csindex perf 000300: %w", context.DeadlineExceeded), true},
		{fmt.Errorf("csindex: code 500: 服务器异常"), false},
	} {
		if got := retryablePerf(tc.err); got != tc.want {
			t.Errorf("%v: got %v want %v", tc.err, got, tc.want)
		}
	}
}

func TestPerfSegmentsSplitLongRanges(t *testing.T) {
	from := time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	segs := PerfSegments(from, to)
	if len(segs) != 11 || !segs[0][0].Equal(from) || !segs[len(segs)-1][1].Equal(to) {
		t.Fatalf("segments: %v", segs)
	}
	for i := 1; i < len(segs); i++ {
		if !segs[i][0].Equal(segs[i-1][1].AddDate(0, 0, 1)) {
			t.Fatalf("segments must be contiguous: %v / %v", segs[i-1], segs[i])
		}
	}
	if short := PerfSegments(to.AddDate(0, 0, -10), to); len(short) != 1 {
		t.Fatalf("daily incremental range must stay one request: %v", short)
	}
}

func TestFetchPerfSegmentsMergesAndRetriesPerSegment(t *testing.T) {
	cache := PerfCache{backoff: []time.Duration{0, 0}}
	from := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	calls := map[string]int{}
	rows, err := FetchPerfSegments(t.Context(), &cache, "000300", from, to, func(_ context.Context, a, b time.Time) ([]Row, error) {
		key := a.Format(time.DateOnly)
		calls[key]++
		if key == "2023-01-01" && calls[key] == 1 {
			return nil, &ds.HTTPError{Status: 502} // 中间一段第一次失败，只重试这一段
		}
		return []Row{{Date: a.Format(time.DateOnly), Close: new(1.0)}, {Date: b.Format(time.DateOnly), Close: new(2.0)}}, nil
	})
	if err != nil || len(rows) != 6 || rows[0].Date != "2021-01-01" || rows[len(rows)-1].Date != "2026-06-30" {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if calls["2021-01-01"] != 1 || calls["2023-01-01"] != 2 || calls["2025-01-01"] != 1 {
		t.Fatalf("calls: %v", calls)
	}
}

// V3：同一时刻只有一个中证官网请求在途（不同指数、不同区间也一样）。
func TestPerfCacheSerializesRequests(t *testing.T) {
	var cache PerfCache
	var inFlight, peak atomic.Int32
	var wg sync.WaitGroup
	now := time.Now()
	for i := range 3 {
		wg.Go(func() {
			_, _ = cache.Fetch(t.Context(), fmt.Sprintf("00098%d", i), now, now, func(context.Context) ([]Row, error) {
				n := inFlight.Add(1)
				for {
					old := peak.Load()
					if n <= old || peak.CompareAndSwap(old, n) {
						break
					}
				}
				time.Sleep(20 * time.Millisecond)
				inFlight.Add(-1)
				return []Row{{Date: now.Format(time.DateOnly), Close: new(1.0)}}, nil
			})
		})
	}
	wg.Wait()
	if peak.Load() != 1 {
		t.Fatalf("concurrent csindex requests: %d", peak.Load())
	}
}

// V3：长历史某一段被 403 时，带回失败前已拿到的部分（调用方先落库，下次从断点续拉）。
func TestFetchReturnsPartialHistoryOnBlockedSegment(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("startDate") != "19980105" {
			return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader("blocked"))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"code":"200","data":[{"tradeDate":"19980105","close":1000,"peg":20},{"tradeDate":"19991230","close":1100,"peg":21}]}`))}, nil
	})}
	from := time.Date(1998, 1, 5, 0, 0, 0, 0, time.UTC) // 区间只在本测试里使用，避免命中共享缓存
	to := time.Date(2001, 6, 29, 0, 0, 0, 0, time.UTC)
	s := &Source{http: client, now: func() time.Time { return to.AddDate(0, 0, 1) }}
	_, err := s.Fetch(t.Context(), ds.CNHS300PE, from, to)
	var partial *ds.PartialFetchError
	if !errors.As(err, &partial) || partial.Source != Name || len(partial.Points) != 2 || partial.Points[1].Value != 21 || !ds.IsBlocked(err) {
		t.Fatalf("partial: %+v err=%v", partial, err)
	}
}

func TestPerfCacheFetchOnceDoesNotRetry(t *testing.T) {
	cache := PerfCache{backoff: []time.Duration{0, 0, 0}}
	now := time.Now()
	calls := 0
	if _, err := cache.FetchOnce(t.Context(), "000922", now, now, func(context.Context) ([]Row, error) {
		calls++
		return nil, context.DeadlineExceeded
	}); err == nil || calls != 1 {
		t.Fatalf("FetchOnce must try exactly once: err=%v calls=%d", err, calls)
	}
}

func TestRegisteredSourceDefaultsNowWhenEnvHasNone(t *testing.T) {
	src, err := ds.BuildSource(Name, ds.Env{})
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := src.(*Source); !ok || s.now == nil {
		t.Fatalf("空 Env 建出的中证源缺少时钟：%#v", src)
	}
}
