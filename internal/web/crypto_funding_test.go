package web

import (
	"context"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fundingTestTransport func(*http.Request) (*http.Response, error)

func (f fundingTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCryptoFundingCachesFallbackAndOutage(t *testing.T) {
	var monitor fundingMonitor
	monitor.configure([]string{"other", "okx", "binance"}, "")
	transport := monitor.client.Transport.(*http.Transport)
	if transport.Proxy != nil {
		t.Fatal("direct mode must ignore environment proxies")
	}
	calls, down := 0, false
	monitor.client.Transport = fundingTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		status, body := http.StatusOK, ""
		switch {
		case down:
			status = http.StatusServiceUnavailable
		case r.URL.Host == "www.okx.com":
			if r.URL.Query().Get("instId") != "BTC-USDT-SWAP" {
				t.Fatalf("OKX instrument=%q", r.URL)
			}
			status = http.StatusTooManyRequests
		case r.URL.Path == "/fapi/v1/premiumIndex":
			body = `{"lastFundingRate":"0.0001"}`
		case r.URL.Path == "/fapi/v1/fundingInfo":
			body = `[{"symbol":"BTCUSDT","fundingIntervalHours":4}]`
		default:
			t.Fatalf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	now, ctx := time.Now(), context.Background()
	rate := monitor.rate(ctx, "BTCUSDT", now)
	if rate == nil || rate.Source != "binance" || rate.Hours != 4 || rate.Annual == nil || math.Abs(*rate.Annual-0.219) > 1e-12 || calls != 3 {
		t.Fatalf("rate=%+v calls=%d", rate, calls)
	}
	if cached := monitor.rate(ctx, "BTCUSDT", now.Add(4*time.Minute)); cached != rate || calls != 3 {
		t.Fatalf("cache miss: %+v calls=%d", cached, calls)
	}
	down = true
	if got := monitor.rate(ctx, "BTCUSDT", now.Add(5*time.Minute)); got != nil || calls != 5 {
		t.Fatalf("failed venues: %+v calls=%d", got, calls)
	}
	if got := monitor.rate(ctx, "BTCUSDT", now.Add(6*time.Minute)); got != nil || calls != 5 {
		t.Fatalf("outage must be cached: %+v calls=%d", got, calls)
	}
	monitor.configure([]string{"okx"}, "http://127.0.0.1:9999")
	proxy, err := monitor.client.Transport.(*http.Transport).Proxy(&http.Request{})
	if err != nil || proxy.Host != "127.0.0.1:9999" || len(monitor.entries) != 0 {
		t.Fatalf("proxy/cache: %v %v %d", proxy, err, len(monitor.entries))
	}
	monitor.client.Transport = fundingTestTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"code":"0","data":[{"fundingRate":"-0.0002","fundingTime":"1796000000000","nextFundingTime":"1796028800000"}]}`))}, nil
	})
	rate = monitor.rate(ctx, "BTCUSDT", now)
	if rate == nil || rate.Source != "okx" || rate.Rate != -0.0002 || rate.Hours != 8 || rate.Annual == nil || math.Abs(*rate.Annual+0.219) > 1e-12 {
		t.Fatalf("OKX rate=%+v", rate)
	}
}
