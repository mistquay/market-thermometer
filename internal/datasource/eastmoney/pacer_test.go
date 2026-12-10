package eastmoney

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

// M9：财报接口被限流（429）后，共用同一 Pacer 的 datacenter 指标请求直接失败、不再打到服务端。
func TestFundamentalAndDatacenterShareCooldown(t *testing.T) {
	var fundamentalCalls, datacenterCalls atomic.Int32
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fundamentalCalls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer limited.Close()
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		datacenterCalls.Add(1)
		_, _ = w.Write([]byte(`{"success":true,"code":0,"result":{"pages":1,"data":[]}}`))
	}))
	defer ok.Close()

	gate := &ds.Pacer{Name: "东财", Cooldown: time.Minute}
	ctx := context.Background()
	fund := &FundamentalSource{Client: limited.Client(), Endpoint: limited.URL, Codes: []string{"600000"}, Pacer: gate}
	if _, err := fund.Quarter(ctx, "2026-09-30"); !ds.IsBlocked(err) {
		t.Fatalf("want blocked error, got %v", err)
	}
	if got := fundamentalCalls.Load(); got != 1 {
		t.Fatalf("429 must not be retried: %d requests", got)
	}

	now := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	metric := &Source{http: rewriteClient(ok.URL), now: func() time.Time { return now }, pacer: gate}
	if _, err := metric.datacenter(ctx, "RPTA_WEB_TREASURYYIELD", "SOLAR_DATE", "EMM00166466", now, now); err == nil {
		t.Fatal("datacenter should fail fast while the shared pacer is cooling down")
	}
	if got := datacenterCalls.Load(); got != 0 {
		t.Fatalf("datacenter hit the server during shared cooldown: %d requests", got)
	}
}

// 生产路径默认用进程级共享的 ds.Eastmoney（job/fundamental.go 用零值 FundamentalSource）。
func TestDefaultsUseSharedEastmoneyPacer(t *testing.T) {
	src, err := ds.BuildSource(Name, ds.Env{HTTP: http.DefaultClient, Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	if got := src.(*Source).emPacer(); got != ds.Eastmoney {
		t.Fatal("registered eastmoney source must use ds.Eastmoney")
	}
	if got := (&Source{}).emPacer(); got != ds.Eastmoney {
		t.Fatal("zero Source must fall back to ds.Eastmoney")
	}
}

// 两融买入额与流通市值同表：并发或先后取这两项只发一次请求，只占共享限速器的一个时隙
// （极速同步并发取指标、主源预算 2.5 秒，三个时隙排不进预算）。
func TestSameReportMetricsShareOneRequest(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.URL.Query().Get("columns"); got != "DIM_DATE,RZMRE,LTSZ" {
			t.Errorf("columns = %q", got)
		}
		_, _ = w.Write([]byte(`{"success":true,"code":0,"result":{"pages":1,"data":[{"DIM_DATE":"2026-11-24 00:00:00","RZMRE":1.5,"LTSZ":2.5}]}}`))
	}))
	defer srv.Close()
	now := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	from := now.AddDate(0, 0, -10)
	ctx := context.Background()

	// 并发：singleflight 合并。
	s := &Source{http: rewriteClient(srv.URL), now: func() time.Time { return now }, pacer: &ds.Pacer{Name: "test"}}
	type result struct {
		pts []ds.Point
		err error
	}
	margin, float := make(chan result, 1), make(chan result, 1)
	go func() { pts, err := s.Fetch(ctx, ds.CNMarginBuy, from, now); margin <- result{pts, err} }()
	go func() { pts, err := s.Fetch(ctx, ds.CNMarketFloatMV, from, now); float <- result{pts, err} }()
	m, f := <-margin, <-float
	if m.err != nil || f.err != nil || len(m.pts) != 1 || len(f.pts) != 1 || m.pts[0].Value != 1.5 || f.pts[0].Value != 2.5 {
		t.Fatalf("margin=%+v float=%+v", m, f)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("concurrent same-report metrics sent %d requests, want 1", got)
	}

	// 先后：短暂复用上一次的响应。
	calls.Store(0)
	s2 := &Source{http: rewriteClient(srv.URL), now: func() time.Time { return now }, pacer: &ds.Pacer{Name: "test"}}
	if _, err := s2.Fetch(ctx, ds.CNMarginBuy, from, now); err != nil {
		t.Fatal(err)
	}
	if pts, err := s2.Fetch(ctx, ds.CNMarketFloatMV, from, now); err != nil || len(pts) != 1 || pts[0].Value != 2.5 {
		t.Fatalf("float after margin: %+v %v", pts, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("sequential same-report metrics sent %d requests, want 1", got)
	}
}
