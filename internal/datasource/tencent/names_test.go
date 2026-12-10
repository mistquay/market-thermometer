package tencent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestParseQuoteNames(t *testing.T) {
	text := `v_s_sh600519="1~贵州茅台~600519~1525.52~2.52~0.17~28976~442491~~19070.24~GP-A~";
v_s_bj920000="62~安徽凤凰~920000~9.64~0.01~0.10~5758~555.72~~8.84~GP";
v_pv_none_match="1";
v_s_sz000001="51~~000001~12.09";`
	got := parseQuoteNames(text)
	if len(got) != 2 || got["600519"] != "贵州茅台" || got["920000"] != "安徽凤凰" {
		t.Fatalf("got %v", got)
	}
}

func TestQuotePrefix(t *testing.T) {
	for code, want := range map[string]string{"600519": "sh", "000001": "sz", "920000": "bj", "430047": "bj", "510300": "sh", "159915": "sz", "abc": ""} {
		if got := quotePrefix(code); got != want {
			t.Errorf("quotePrefix(%s) = %q, want %q", code, got, want)
		}
	}
}

func TestQuoteNamesDecodesGBK(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RequestURI() // 腾讯的参数写在路径里：/q=s_bj920000
		body, _ := simplifiedchinese.GBK.NewEncoder().String(`v_s_bj920000="62~安徽凤凰~920000~9.64";`)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	client := srv.Client()
	client.Transport = rewriteHost{base: srv.URL, rt: http.DefaultTransport}
	got, err := QuoteNames(context.Background(), client, []string{"920000", "bad"})
	if err != nil {
		t.Fatal(err)
	}
	if got["920000"] != "安徽凤凰" || !strings.Contains(gotQuery, "s_bj920000") || strings.Contains(gotQuery, "bad") {
		t.Fatalf("got %v query %q", got, gotQuery)
	}
}

// rewriteHost 把请求改发到测试服务器。
type rewriteHost struct {
	base string
	rt   http.RoundTripper
}

func (h rewriteHost) RoundTrip(r *http.Request) (*http.Response, error) {
	u := *r.URL
	u.Scheme, u.Host = "http", strings.TrimPrefix(h.base, "http://")
	r2 := r.Clone(r.Context())
	r2.URL = &u
	return h.rt.RoundTrip(r2)
}
