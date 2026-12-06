package szse

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestParseMonthFixture(t *testing.T) {
	body, err := os.ReadFile("testdata/monthlist-2026-12.json")
	if err != nil {
		t.Fatal(err)
	}
	days, err := ParseMonth(body, 2026, 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 31 {
		t.Fatalf("days=%d", len(days))
	}
	open := 0
	for _, d := range days {
		if d.Open {
			open++
		}
		if d.Date == "2026-12-05" && d.Open {
			t.Fatal("2026-12-05 周六应为休市")
		}
		if d.Date == "2026-12-07" && !d.Open {
			t.Fatal("2026-12-07 周一应为交易日")
		}
	}
	if open < 20 || open > 23 {
		t.Fatalf("open days=%d", open)
	}
}

func TestParseMonthRejects(t *testing.T) {
	cases := map[string]string{
		"缺日":    `{"data":[{"jyrq":"2026-02-01","jybz":"0"}]}`,
		"未知标志":  strings.Replace(fullFeb(), `"jybz":"1"`, `"jybz":"2"`, 1),
		"越月":    strings.Replace(fullFeb(), `2026-02-10`, `2026-03-10`, 1),
		"重复":    strings.Replace(fullFeb(), `2026-02-10`, `2026-02-11`, 1),
		"非JSON": `<html>error</html>`,
	}
	for name, body := range cases {
		if _, err := ParseMonth([]byte(body), 2026, 2); err == nil {
			t.Errorf("%s: 应报错", name)
		}
	}
	if _, err := ParseMonth([]byte(`{"data":[]}`), 2026, 2); !errors.Is(err, ErrNotPublished) {
		t.Fatalf("空 data 应为未发布，got %v", err)
	}
	if _, err := ParseMonth([]byte(`{}`), 2026, 2); !errors.Is(err, ErrNotPublished) {
		t.Fatalf("缺 data 应为未发布，got %v", err)
	}
	if _, err := ParseMonth([]byte(fullFeb()), 2026, 2); err != nil {
		t.Fatalf("完整月份应通过: %v", err)
	}
}

func fullFeb() string {
	var b strings.Builder
	b.WriteString(`{"data":[`)
	for d := 1; d <= 28; d++ {
		if d > 1 {
			b.WriteByte(',')
		}
		day := "0" + string(rune('0'+d%10))
		if d >= 10 {
			day = string(rune('0'+d/10)) + string(rune('0'+d%10))
		}
		b.WriteString(`{"jyrq":"2026-02-` + day + `","jybz":"1"}`)
	}
	b.WriteString(`]}`)
	return b.String()
}

func TestClientMonthQueryFormat(t *testing.T) {
	var gotMonth, gotRef string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMonth = r.URL.Query().Get("month")
		gotRef = r.Header.Get("Referer")
		_, _ = w.Write([]byte(fullFeb()))
	}))
	defer srv.Close()
	c := New(srv.Client())
	c.BaseURL = srv.URL + "/api/report/exchange/onepersistenthour/monthList"
	days, err := c.Month(context.Background(), 2026, 2)
	if err != nil || len(days) != 28 {
		t.Fatalf("days=%d err=%v", len(days), err)
	}
	if gotMonth != "2026-2" {
		t.Fatalf("month 参数应不补零，got %q", gotMonth)
	}
	if gotRef == "" {
		t.Fatal("应带 Referer")
	}
	if _, err := c.Month(context.Background(), 2026, 13); err == nil {
		t.Fatal("非法月份应报错")
	}
}
