package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestRunProbesClassifiesResultsInOrder(t *testing.T) {
	history := []ds.SourceHealth{{Host: "ok.example", Requests: 4, Successes: 3, Failures: 1, LastStatus: 200, LastAt: time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC)}}
	probes := []Probe{
		{Name: "ok", Host: "ok.example", Run: func(context.Context) (string, error) { return "3 行", nil }},
		{Name: "warn", Run: func(context.Context) (string, error) { return "", Warnf("返回空数据") }},
		{Name: "blocked", Run: func(context.Context) (string, error) { return "", &ds.HTTPError{Status: 403} }},
		{Name: "slow", Run: func(ctx context.Context) (string, error) { <-ctx.Done(); return "", ctx.Err() }},
		{Name: "panic", Run: func(context.Context) (string, error) { panic("boom") }},
	}
	got := RunProbes(context.Background(), probes, 50*time.Millisecond, history)
	want := []Status{OK, Warn, Fail, Fail, Fail}
	if len(got) != len(want) {
		t.Fatalf("checks: %+v", got)
	}
	for i, c := range got {
		if c.Name != probes[i].Name || c.Status != want[i] || c.Group != GroupUpstream {
			t.Fatalf("check %d = %+v, want status %s", i, c, want[i])
		}
	}
	if !strings.Contains(got[0].Detail, "3 行") || !strings.Contains(got[0].Detail, "库内 75.0%/4 次") || !strings.Contains(got[0].Detail, "最近 200 12-09 15:00") {
		t.Fatalf("ok detail with history: %q", got[0].Detail)
	}
	if !strings.Contains(got[2].Detail, "403") || !strings.Contains(got[2].Detail, "限流") {
		t.Fatalf("blocked detail: %q", got[2].Detail)
	}
	if got[3].Detail != "超时" {
		t.Fatalf("timeout detail: %q", got[3].Detail)
	}
}

func TestSkippedProbesKeepHistory(t *testing.T) {
	history := []ds.SourceHealth{{Host: "tdx", Requests: 2, Successes: 2, LastStatus: 200, LastAt: time.Now()}}
	got := SkippedProbes([]Probe{{Name: "通达信", Host: "tdx"}}, "-offline 未探测", history)
	if len(got) != 1 || got[0].Status != Skip || !strings.Contains(got[0].Detail, "库内 100.0%/2 次") {
		t.Fatalf("skipped: %+v", got)
	}
}

func TestErrorSummaryNeverLeaksURLsOrCredentials(t *testing.T) {
	proxyURL := "http://alice:s3cret@proxy.example:3128"
	cases := []error{
		&url.Error{Op: "Get", URL: "https://api.example/x?token=abc", Err: &net.OpError{Op: "proxyconnect", Net: "tcp", Err: errors.New("dial " + proxyURL + " refused")}},
		&url.Error{Op: "Get", URL: "https://api.example/x", Err: errors.New("unexpected EOF via " + proxyURL)},
		errors.New("plugin said alice:s3cret@proxy.example:3128 is down"),
		&net.DNSError{Err: "no such host", Name: "proxy.example"},
	}
	for _, err := range cases {
		s := ErrorSummary(err)
		for _, secret := range []string{"s3cret", "alice", "token=abc"} {
			if strings.Contains(s, secret) {
				t.Fatalf("summary %q leaks %q", s, secret)
			}
		}
		if s == "" {
			t.Fatalf("empty summary for %v", err)
		}
	}
	if got := ErrorSummary(cases[0]); got != "代理连接失败" {
		t.Fatalf("proxyconnect summary = %q", got)
	}
	if got := ErrorSummary(cases[3]); got != "DNS 解析失败" {
		t.Fatalf("dns summary = %q", got)
	}
}

func TestProxySummaryHidesCredentials(t *testing.T) {
	got, err := ProxySummary("http://alice:s3cret@proxy.example:3128")
	if err != nil || strings.Contains(got, "alice") || strings.Contains(got, "s3cret") || !strings.HasPrefix(got, "http://proxy.example:3128") || !strings.Contains(got, "已隐藏") {
		t.Fatalf("proxy summary = %q, %v", got, err)
	}
	if got, err := ProxySummary(""); got != "" || err != nil {
		t.Fatalf("empty proxy = %q, %v", got, err)
	}
	if _, err := ProxySummary("not a proxy"); err == nil {
		t.Fatal("invalid proxy must error")
	}
}

func TestReportExitCodeOnlyFailsOnFail(t *testing.T) {
	r := &Report{}
	r.Add(Check{Status: OK})
	r.Add(Check{Status: Warn})
	r.Add(Check{Status: Skip})
	r.Finish()
	if !r.Healthy || r.ExitCode() != 0 || r.Warnings != 1 {
		t.Fatalf("warn-only report: %+v", r)
	}
	r.Add(Check{Status: Fail})
	r.Finish()
	if r.Healthy || r.ExitCode() != 1 || r.Failures != 1 {
		t.Fatalf("failing report: %+v", r)
	}
}

func TestHistoryCheckFlagsUnprobedFailures(t *testing.T) {
	history := []ds.SourceHealth{
		{Host: "tdx", Requests: 1, LastStatus: 0},
		{Host: "www.okx.com", Requests: 3, Successes: 2, Failures: 1, LastStatus: 0},
		{Host: "api.binance.com", Requests: 1, Successes: 1, LastStatus: 200},
	}
	c := HistoryCheck(history, []Probe{{Host: "tdx"}})
	if c.Status != Warn || !strings.Contains(c.Detail, "www.okx.com") || strings.Contains(c.Detail, "tdx") || !strings.Contains(c.Detail, "1/2") {
		t.Fatalf("history check: %+v", c)
	}
	if c := HistoryCheck(nil, nil); c.Status != OK {
		t.Fatalf("empty history: %+v", c)
	}
}

func TestWriteTableOneLinePerCheckAndJSON(t *testing.T) {
	r := &Report{Version: "test", Engine: "sqlite-fallback", DataDir: "data", GeneratedAt: time.Now()}
	r.Add(Check{Group: GroupUpstream, Name: "东财 datacenter", Status: OK, LatencyMs: 12, Detail: "14 个点"})
	r.Add(Check{Group: GroupUpstream, Name: "腾讯 K 线", Status: Fail, Detail: "超时"})
	r.Finish()
	var table bytes.Buffer
	if err := WriteTable(&table, r); err != nil {
		t.Fatal(err)
	}
	text := table.String()
	for _, name := range []string{"东财 datacenter", "腾讯 K 线"} {
		if strings.Count(text, name) != 1 {
			t.Fatalf("%s must appear on exactly one line:\n%s", name, text)
		}
	}
	if !strings.Contains(text, "退出码 1") || !strings.Contains(text, "12ms") {
		t.Fatalf("table:\n%s", text)
	}
	var js bytes.Buffer
	if err := WriteJSON(&js, r); err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(js.Bytes(), &back); err != nil || back.Healthy || len(back.Checks) != 2 || back.History == nil {
		t.Fatalf("json round trip: %+v %v\n%s", back, err, js.String())
	}
}

func TestDisplayWidthCountsCJKAsTwo(t *testing.T) {
	if got := displayWidth("上游 ok"); got != 7 {
		t.Fatalf("width = %d", got)
	}
}
