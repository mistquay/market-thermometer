package binance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestKlines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v3/klines") || r.URL.Query().Get("symbol") != "BTCUSDT" {
			t.Errorf("bad request %s", r.URL)
		}
		// 两根已收盘的日线 + 一根未收盘
		w.Write([]byte(`[[1795536000000,"100","110","90","105","12.5",1795622399999,"1300.5",10,"1","1","0"],
			[1795622400000,"105","120","100","118","8",1795708799999,"900",5,"1","1","0"],
			[1795708800000,"118","119","117","118.5","1",1795795199999,"118",1,"1","1","0"]]`))
	}))
	defer srv.Close()
	now := time.UnixMilli(1795708800000 + 3600_000)
	s := &Source{bases: []string{srv.URL}, http: srv.Client(), now: func() time.Time { return now }}
	ks, err := s.Klines(context.Background(), "BTCUSDT", "1d", 1795536000000, now.UnixMilli())
	if err != nil || len(ks) != 2 || ks[1].Close != 118 || ks[0].Quote != 1300.5 || ks[0].Volume != 12.5 {
		t.Fatalf("klines %+v %v", ks, err)
	}
}

const oneKline = `[[1795536000000,"100","110","90","105","12.5",1795622399999,"1300.5",10,"1","1","0"]]`

// X1：主站 451 短路 30 分钟并切换镜像；短路期内不再请求主站；到期后重新探测。
func TestBinanceFallsBackToMirrorOn451AndRecovers(t *testing.T) {
	var primaryCalls, mirrorCalls atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		primaryCalls.Add(1)
		w.WriteHeader(http.StatusUnavailableForLegalReasons)
	}))
	defer primary.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mirrorCalls.Add(1)
		w.Write([]byte(oneKline))
	}))
	defer mirror.Close()
	clock := time.UnixMilli(1795708800000)
	s := &Source{bases: []string{primary.URL, mirror.URL}, http: mirror.Client(), now: func() time.Time { return clock }}
	ctx := context.Background()
	if _, err := s.Klines(ctx, "BTCUSDT", "1d", 1795536000000, 1795622400000); err != nil || primaryCalls.Load() != 1 || mirrorCalls.Load() != 1 {
		t.Fatalf("first fallthrough: err=%v primary=%d mirror=%d", err, primaryCalls.Load(), mirrorCalls.Load())
	}
	if _, err := s.Klines(ctx, "BTCUSDT", "1d", 1795536000000, 1795622400000); err != nil || primaryCalls.Load() != 1 || mirrorCalls.Load() != 2 {
		t.Fatalf("blocked primary must be skipped: err=%v primary=%d mirror=%d", err, primaryCalls.Load(), mirrorCalls.Load())
	}
	clock = clock.Add(31 * time.Minute)
	if _, err := s.Klines(ctx, "BTCUSDT", "1d", 1795536000000, 1795622400000); err != nil || primaryCalls.Load() != 2 || mirrorCalls.Load() != 3 {
		t.Fatalf("expired primary must be probed again: err=%v primary=%d mirror=%d", err, primaryCalls.Load(), mirrorCalls.Load())
	}
	healthy := false
	for _, h := range ds.SourceHealthSnapshot() {
		if strings.Contains(primary.URL, h.Host) && h.LastStatus == http.StatusUnavailableForLegalReasons {
			healthy = true
		}
	}
	if !healthy {
		t.Fatal("451 未记入源健康")
	}
}

// X1：403 同样短路；全部候选短路时报错且不再发请求。
func TestBinance403ShortCircuitAllCandidates(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	clock := time.UnixMilli(1795708800000)
	s := &Source{bases: []string{srv.URL, srv.URL}, http: srv.Client(), now: func() time.Time { return clock }}
	ctx := context.Background()
	if _, err := s.Klines(ctx, "BTCUSDT", "1d", 1795536000000, 1795622400000); err == nil || calls.Load() != 1 {
		t.Fatalf("first 403: err=%v calls=%d", err, calls.Load())
	}
	_, err := s.Klines(ctx, "BTCUSDT", "1d", 1795536000000, 1795622400000)
	if err == nil || calls.Load() != 1 || !strings.Contains(err.Error(), "短路") {
		t.Fatalf("all blocked must error without requests: err=%v calls=%d", err, calls.Load())
	}
}

// X1：固定地址（单一候选）时不切换到其他地址。
func TestBinancePinnedBaseDoesNotSwitch(t *testing.T) {
	var primaryCalls, mirrorCalls atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		primaryCalls.Add(1)
		w.WriteHeader(http.StatusUnavailableForLegalReasons)
	}))
	defer primary.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mirrorCalls.Add(1)
		w.Write([]byte(oneKline))
	}))
	defer mirror.Close()
	clock := time.UnixMilli(1795708800000)
	s := &Source{bases: []string{primary.URL}, http: primary.Client(), now: func() time.Time { return clock }}
	if _, err := s.Klines(context.Background(), "BTCUSDT", "1d", 1795536000000, 1795622400000); err == nil || primaryCalls.Load() != 1 || mirrorCalls.Load() != 0 {
		t.Fatalf("pinned base must not switch: err=%v primary=%d mirror=%d", err, primaryCalls.Load(), mirrorCalls.Load())
	}
}
