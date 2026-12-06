package news

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/cninfo"
)

func TestCLSSignMatchesReference(t *testing.T) {
	got := clsSignedQuery(map[string]string{"appName": "CailianpressWeb", "os": "web", "sv": "7.7.5", "last_time": "", "refresh_type": "1", "rn": "30"})
	// 参考实现（md5(sha1(字典序 query))）用 Python 独立计算的结果
	want := "appName=CailianpressWeb&last_time=&os=web&refresh_type=1&rn=30&sv=7.7.5&sign=ac0a14ca033084645bc4a6944c698bcd"
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestParseCLSFixture(t *testing.T) {
	body, err := os.ReadFile("testdata/cls_roll_list.json")
	if err != nil {
		t.Fatal(err)
	}
	items, err := parseCLS(body, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Fatalf("items=%d", len(items))
	}
	for _, it := range items {
		if !strings.HasPrefix(it.ID, "cls_telegraph:") || it.Source != clsName || it.TS < 1.7e12 || it.Market != "cn" {
			t.Fatalf("bad item %+v", it)
		}
		if strings.ContainsAny(it.Title+it.Content, "<>") {
			t.Fatalf("应为纯文本: %q", it.Title+it.Content)
		}
		if it.URL != "" && !strings.HasPrefix(it.URL, "https://") && !strings.HasPrefix(it.URL, "http://") {
			t.Fatalf("非法外链: %q", it.URL)
		}
	}
	last := items[3]
	if last.Title != "示例公司签订重大合同" {
		t.Fatalf("应从【】提取标题: %q", last.Title)
	}
	if last.URL != "" {
		t.Fatalf("javascript: 链接必须被拒绝: %q", last.URL)
	}
	if last.Importance != 2 || len(last.Codes) != 1 || last.Codes[0] != "600519" {
		t.Fatalf("A 级加分与 stock_list 代码: %+v", last)
	}
	for _, bad := range []string{`{"errno":1,"msg":"sign error"}`, `{"errno":0,"data":null}`, `<html>`, `{"errno":0,"data":{"roll_data":"x"}}`} {
		if _, err := parseCLS([]byte(bad), time.Now()); err == nil {
			t.Errorf("%s 应报错", bad)
		}
	}
}

func TestCLSFetchSendsSignedRequest(t *testing.T) {
	body, _ := os.ReadFile("testdata/cls_roll_list.json")
	var gotSign, gotRef string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSign = r.URL.Query().Get("sign")
		gotRef = r.Header.Get("Referer")
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	s := newCLS(srv.Client())
	s.endpoint = srv.URL + "/v1/roll/get_roll_list"
	s.interval = 0
	items, _, err := s.Fetch(context.Background(), "")
	if err != nil || len(items) != 4 {
		t.Fatalf("items=%d err=%v", len(items), err)
	}
	if len(gotSign) != 32 || gotRef != "https://www.cls.cn/" {
		t.Fatalf("sign=%q ref=%q", gotSign, gotRef)
	}
	found := false
	host := strings.TrimPrefix(srv.URL, "http://")
	for _, h := range ds.SourceHealthSnapshot() {
		if h.Host == host && h.Successes > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("应记录 source health")
	}
}

func TestBuiltinIncludesP10Sources(t *testing.T) {
	names := map[string]bool{}
	for _, s := range NewBuiltin(nil) {
		names[s.Name()] = true
	}
	if !names["cls_telegraph"] || !names["cninfo_notice"] {
		t.Fatalf("names=%v", names)
	}
}

func TestCninfoNoticeToNews(t *testing.T) {
	body, err := os.ReadFile("../cninfo/testdata/query_market.json")
	if err != nil {
		t.Fatal(err)
	}
	anns, err := cninfo.ParseQuery(body)
	if err != nil || len(anns) == 0 {
		t.Fatalf("anns=%d err=%v", len(anns), err)
	}
	items := announcementsToNews(anns, time.Now())
	for _, it := range items {
		if !strings.HasPrefix(it.ID, "cninfo_notice:") || len(it.Codes) != 1 || !strings.HasPrefix(it.URL, "https://static.cninfo.com.cn/finalpage/") {
			t.Fatalf("bad %+v", it)
		}
		if it.Tags[0] != "announcement" {
			t.Fatalf("tags=%v", it.Tags)
		}
	}
}
