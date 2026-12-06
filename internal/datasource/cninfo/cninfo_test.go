package cninfo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseQueryFixture(t *testing.T) {
	for _, f := range []string{"testdata/query_600519.json", "testdata/query_market.json"} {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		anns, err := ParseQuery(body)
		if err != nil || len(anns) != 3 {
			t.Fatalf("%s anns=%d err=%v", f, len(anns), err)
		}
		for _, a := range anns {
			if a.ID == "" || len(a.Code) != 6 || a.Title == "" || a.Date < "2026-01-01" || a.Category == "" {
				t.Fatalf("bad %+v", a)
			}
			if !strings.HasPrefix(a.URL, "https://www.cninfo.com.cn/new/disclosure/detail?annoId=") || !strings.HasPrefix(a.PDFURL, "https://static.cninfo.com.cn/finalpage/") {
				t.Fatalf("links %+v", a)
			}
			if strings.ContainsAny(a.Title, "<>") {
				t.Fatalf("应为纯文本 %q", a.Title)
			}
		}
	}
}

func TestParseQueryRejectsAndSanitizes(t *testing.T) {
	if _, err := ParseQuery([]byte(`<html>`)); err == nil {
		t.Fatal("非 JSON 应报错")
	}
	if _, err := ParseQuery([]byte(`{"announcements":[]}`)); err == nil {
		t.Fatal("缺 totalAnnouncement 应报错")
	}
	if anns, err := ParseQuery([]byte(`{"totalAnnouncement":0,"announcements":null}`)); err != nil || len(anns) != 0 {
		t.Fatalf("无公告 anns=%v err=%v", anns, err)
	}
	body := `{"totalAnnouncement":2,"announcements":[
{"secCode":"600519","secName":"贵州茅台","announcementId":"1","announcementTitle":"<em>关于</em>回购股份&amp;进展的公告","announcementTime":1796451134000,"adjunctUrl":"../../etc/passwd"},
{"secCode":"60051X","secName":"坏代码","announcementId":"2","announcementTitle":"x","announcementTime":1796451134000,"adjunctUrl":"finalpage/2026-12-05/2.PDF"}]}`
	anns, err := ParseQuery([]byte(body))
	if err != nil || len(anns) != 1 {
		t.Fatalf("anns=%v err=%v", anns, err)
	}
	if anns[0].Title != "关于回购股份&进展的公告" || anns[0].Category != "回购" || anns[0].PDFURL != "" {
		t.Fatalf("got %+v", anns[0])
	}
	for _, bad := range []string{"javascript:alert(1)", "ftp://x/y", "//host/p", "data:text/html,1"} {
		if SafeURL(bad) != "" {
			t.Errorf("%s 应被拒绝", bad)
		}
	}
}

func TestClientAnnouncementsUsesOrgMap(t *testing.T) {
	orgBody, _ := os.ReadFile("testdata/szse_stock.json")
	q, _ := os.ReadFile("testdata/query_600519.json")
	var forms []url.Values
	orgCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "szse_stock.json") {
			orgCalls++
			_, _ = w.Write(orgBody)
			return
		}
		_ = r.ParseForm()
		if r.Header.Get("Referer") == "" || r.Header.Get("Origin") == "" {
			http.Error(w, "no ref", 403)
			return
		}
		forms = append(forms, r.PostForm)
		_, _ = w.Write(q)
	}))
	defer srv.Close()
	c := New(srv.Client())
	c.OrgURL, c.QueryURL, c.Interval = srv.URL+"/new/data/szse_stock.json", srv.URL+"/new/hisAnnouncement/query", time.Millisecond
	if _, err := c.Announcements(context.Background(), "601318", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Announcements(context.Background(), "600000", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Latest(context.Background(), 5); err != nil {
		t.Fatal(err)
	}
	if forms[0].Get("stock") != "601318,9900002221" || forms[1].Get("stock") != "600000,gssh0600000" || forms[2].Get("stock") != "" || forms[0].Get("tabName") != "fulltext" {
		t.Fatalf("forms=%v", forms)
	}
	if orgCalls != 1 {
		t.Fatalf("orgId 映射应缓存，calls=%d", orgCalls)
	}
	if _, err := c.Announcements(context.Background(), "abc", 5); err == nil {
		t.Fatal("非法代码应报错")
	}
}
