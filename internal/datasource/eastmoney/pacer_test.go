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
