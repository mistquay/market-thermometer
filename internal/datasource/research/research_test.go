package research

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type fakeSite struct {
	emFail   atomic.Bool
	calls    atomic.Int32
	sseCalls atomic.Int32
}

func newTestClient(t *testing.T, site *fakeSite) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		site.calls.Add(1)
		p := r.URL.Path
		switch {
		case p == "/report/list" || p == "/api/data/v1/get":
			if site.emFail.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if p == "/report/list" {
				_, _ = w.Write(fixture(t, "em_report.json"))
				return
			}
			switch r.URL.Query().Get("reportName") {
			case "RPTA_WEB_RATE":
				_, _ = w.Write(fixture(t, "em_lpr.json"))
			case "RPT_DAILYBILLBOARD_DETAILSNEW":
				if strings.Contains(r.URL.Query().Get("filter"), "SECURITY_CODE") {
					_, _ = w.Write([]byte(`{"version":null,"result":null,"success":false,"message":"返回数据为空","code":9201}`))
					return
				}
				_, _ = w.Write(fixture(t, "em_lhb_market.json"))
			}
		case strings.HasSuffix(p, "vReport_List/kind/search/index.phtml"):
			_, _ = w.Write(fixture(t, "sina_report.html"))
		case p == "/newircs/index/queryKeyboardInfo":
			_, _ = w.Write(fixture(t, "irm_keyboard.json"))
		case p == "/newircs/company/question":
			if r.URL.Query().Get("orgId") == "" || r.URL.Query().Get("stockcode") != "000001" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write(fixture(t, "irm_question.json"))
		case p == "/allcompany.do":
			site.sseCalls.Add(1)
			_ = r.ParseForm()
			if r.PostForm.Get("page") == "1" {
				_, _ = w.Write(fixture(t, "sse_allcompany_p1.json"))
				return
			}
			_, _ = w.Write([]byte(`{"content":"没有任何上市公司的信息"}`))
		case p == "/ajax/userfeeds.do":
			_ = r.ParseForm()
			if r.PostForm.Get("uid") != "65" {
				_, _ = w.Write([]byte(`<div class="m_feed_note">近1个月暂无回复</div>`))
				return
			}
			_, _ = w.Write(fixture(t, "sse_userfeeds_65.html"))
		case p == "/api/report/ShowReport/data":
			_, _ = w.Write(fixture(t, "szse_lhb.json"))
		case p == "/diaochatongjisi/116219/116319/index.html":
			_, _ = w.Write(fixture(t, "pbc_index.html"))
		case p == "/diaochatongjisi/116219/116319/2026ntjsj/index.html":
			_, _ = w.Write(fixture(t, "pbc_2026.html"))
		case p == "/diaochatongjisi/116219/116319/2026ntjsj/shrzgm/index.html":
			_, _ = w.Write(fixture(t, "pbc_sf_topic.html"))
		case strings.HasSuffix(p, ".xlsx"):
			_, _ = w.Write(fixture(t, "pbc_sf.xlsx"))
		case p == "/sj/zxfb/":
			_, _ = w.Write(fixture(t, "nbs_index.html"))
		case strings.HasPrefix(p, "/sj/zxfb/202611/"):
			_, _ = w.Write(fixture(t, "nbs_pmi.html"))
		case p == "/cbweb-pbc-web/pbc/historyQuery":
			_, _ = w.Write(fixture(t, "chinabond.html"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := New(srv.Client())
	c.URLs = URLs{EMReport: srv.URL + "/report/list", EMData: srv.URL + "/api/data/v1/get",
		SinaReport: srv.URL + "/q/go.php/vReport_List/kind/search/index.phtml", IRMBase: srv.URL, SSEBase: srv.URL,
		SZSEReport: srv.URL + "/api/report/ShowReport/data", PBCBase: srv.URL, NBSIndex: srv.URL + "/sj/zxfb/", ChinaBond: srv.URL + "/cbweb-pbc-web/pbc/historyQuery"}
	c.Now = func() time.Time { return time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC) }
	for _, p := range []**ds.Pacer{&c.EM, &c.Sina, &c.IRM, &c.SSE, &c.SZSE, &c.Macro, &c.Stats, &c.Bond} {
		*p = &ds.Pacer{Name: "测试", Cooldown: time.Minute}
	}
	return c
}

func TestReportsEastmoneyAndConsensus(t *testing.T) {
	c := newTestClient(t, &fakeSite{})
	res, err := c.Reports(context.Background(), "600519", 5)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "eastmoney" || len(res.Items) != 5 || res.Consensus == nil || res.Consensus.Orgs == 0 || len(res.Consensus.Years) == 0 {
		t.Fatalf("res=%+v", res)
	}
	for i, it := range res.Items {
		if it.Title == "" || it.Org == "" || len(it.EPS) != 3 || (it.URL != "" && !strings.HasPrefix(it.URL, "https://pdf.dfcfw.com/pdf/H3_")) {
			t.Fatalf("item=%+v", it)
		}
		if i > 0 && it.Date > res.Items[i-1].Date {
			t.Fatal("应按日期倒序")
		}
	}
	y := res.Consensus.Years[0]
	if y.Year != 2026 || y.Min > y.EPS || y.Max < y.EPS {
		t.Fatalf("consensus=%+v", res.Consensus)
	}
	if _, err := c.Reports(context.Background(), "60051", 5); err == nil {
		t.Fatal("非法代码应报错")
	}
}

func TestReportsFallbackToSina(t *testing.T) {
	site := &fakeSite{}
	site.emFail.Store(true)
	c := newTestClient(t, site)
	res, err := c.Reports(context.Background(), "600519", 20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "sina" || len(res.Items) != 3 || res.Consensus != nil || res.Note == "" {
		t.Fatalf("res=%+v", res)
	}
	for _, it := range res.Items {
		if it.Org == "" || it.Date < "2026-01-01" || !strings.HasPrefix(it.URL, "https://") || strings.ContainsAny(it.Title, "<>") {
			t.Fatalf("sina item=%+v", it)
		}
	}
	// 东财 403 后共享限速器进入熔断：再次请求直接走备胎而不打东财
	before := site.calls.Load()
	if _, err := c.Reports(context.Background(), "600519", 20); err != nil {
		t.Fatal(err)
	}
	if site.calls.Load()-before != 1 {
		t.Fatalf("熔断期不应再请求东财，calls=%d", site.calls.Load()-before)
	}
}

func TestParseSinaEmptyAndBroken(t *testing.T) {
	gbk := func(s string) []byte { b, _ := gbkEncode(s); return b }
	if items, empty, err := ParseSinaReports(gbk("<html>没有找到相关内容..</html>")); err != nil || !empty || len(items) != 0 {
		t.Fatalf("empty page: %v %v %v", items, empty, err)
	}
	if _, _, err := ParseSinaReports(gbk("<html>维护中</html>")); err == nil {
		t.Fatal("结构改变应报错")
	}
	if _, _, err := ParseSinaReports(gbk(`<table class="tb_01">研究员<tr><td>1</td><td>x</td></tr></table>`)); err == nil {
		t.Fatal("带序号行解析不出应报错")
	}
}

func TestQAIRMAndSSE(t *testing.T) {
	site := &fakeSite{}
	c := newTestClient(t, site)
	sz, err := c.QA(context.Background(), "000001", 3)
	if err != nil || sz.Source != "cninfo_irm" || len(sz.Items) != 3 {
		t.Fatalf("irm=%+v err=%v", sz, err)
	}
	for _, q := range sz.Items {
		if q.Code != "000001" || q.Question == "" || !strings.HasPrefix(q.QuestionTime, "2026-") || strings.ContainsAny(q.Question+q.Answer, "<>") {
			t.Fatalf("irm item=%+v", q)
		}
	}
	sh, err := c.QA(context.Background(), "600000", 5)
	if err != nil || sh.Source != "sse_e" || len(sh.Items) == 0 {
		t.Fatalf("sse=%+v err=%v", sh, err)
	}
	for _, q := range sh.Items {
		if q.Code != "600000" || q.Question == "" || len(q.QuestionTime) != 16 || (q.Answer != "" && len(q.AnswerTime) != 16) {
			t.Fatalf("sse item=%+v", q)
		}
	}
	first := site.sseCalls.Load()
	if _, err := c.QA(context.Background(), "600000", 5); err != nil {
		t.Fatal(err)
	}
	if site.sseCalls.Load() != first {
		t.Fatal("uid 应缓存，不应重复翻公司列表")
	}
	if _, err := c.QA(context.Background(), "920001", 5); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("北交所应不支持: %v", err)
	}
	if _, err := c.QA(context.Background(), "609999", 5); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("不存在的沪市公司应为不支持: %v", err)
	}
}

func TestSSETimeFormats(t *testing.T) {
	now := time.Date(2026, 1, 3, 2, 0, 0, 0, time.UTC) // 北京 10:00
	cases := map[string]string{
		"2026年10月21日 17:47": "2026-10-21 17:47", "昨天 18:22": "2026-01-02 18:22", "今天 09:05": "2026-01-03 09:05",
		"12-31 08:00": "2025-12-31 08:00", "5分钟前": "2026-01-03 09:55", "刚刚": "2026-01-03 10:00", "08:30": "2026-01-03 08:30",
	}
	for in, want := range cases {
		if got, ok := SSETime(in, now); !ok || got != want {
			t.Errorf("%q → %q,%v want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"2026年2月30日 10:00", "25:00", "上周", ""} {
		if _, ok := SSETime(bad, now); ok {
			t.Errorf("%q 应认不出", bad)
		}
	}
	if _, err := ParseSSEFeed(`<div>改版</div>`, now); err == nil {
		t.Fatal("无问答也无暂无提示应报错")
	}
	if items, err := ParseSSEFeed(`<div class="m_feed_note">近1个月暂无回复</div>`, now); err != nil || len(items) != 0 {
		t.Fatalf("暂无提示应为空: %v %v", items, err)
	}
}

func TestLHB(t *testing.T) {
	site := &fakeSite{}
	c := newTestClient(t, site)
	recs, err := c.StockLHB(context.Background(), "002475", 90)
	if err != nil || len(recs) != 0 {
		t.Fatalf("9201 应为空: %v %v", recs, err)
	}
	m, err := c.MarketLHBOn(context.Background(), "2026-12-04")
	if err != nil || m.Source != "eastmoney" || len(m.Items) != 5 || m.Total != 87 || !m.Partial {
		t.Fatalf("market=%+v err=%v", m, err)
	}
	if m.Items[0].NetBuy == nil || m.Items[0].Reason == "" || m.Items[0].Date != "2026-12-04" {
		t.Fatalf("item=%+v", m.Items[0])
	}
	if _, err := c.MarketLHBOn(context.Background(), "2026-12-05"); err == nil {
		t.Fatal("返回日期与请求不符应报错")
	}
	site.emFail.Store(true)
	m, err = c.MarketLHBOn(context.Background(), "2026-12-04")
	if err != nil || m.Source != "szse" || !m.Partial || m.Total != 42 || len(m.Items) != 10 || m.Note == "" {
		t.Fatalf("szse fallback=%+v err=%v", m, err)
	}
}

func TestMacro(t *testing.T) {
	c := newTestClient(t, &fakeSite{})
	sf, err := c.SocialFinancing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sf.Year != 2026 || len(sf.Months) != 10 || sf.Months[0].Month != "2026-01" || sf.Months[0].Total != 72185 || sf.Months[9].Month != "2026-10" || sf.Months[9].Total != 11429 {
		t.Fatalf("sf=%+v", sf)
	}
	p, err := c.PMI(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Period != "2026-11" || p.Manufacturing != 49.4 || p.NonManufacturing != 49.7 || p.Composite != 50.0 || p.Large == nil || *p.Large != 49.6 || p.Medium == nil || p.Small == nil {
		t.Fatalf("pmi=%+v", p)
	}
	lpr, err := c.LPR(context.Background(), 2)
	if err != nil || len(lpr) != 2 || lpr[0].Date != "2026-11-20" || lpr[0].OneYear != 3 || lpr[0].FiveYear == nil || *lpr[0].FiveYear != 3.5 {
		t.Fatalf("lpr=%+v err=%v", lpr, err)
	}
	yc, err := c.TreasuryCurve(context.Background())
	if err != nil || yc.Date != "2026-12-04" || yc.Yields["10y"] != 1.558 || yc.Prev != "2026-12-03" {
		t.Fatalf("curve=%+v err=%v", yc, err)
	}
}

func TestPMIFallbackPhrasings(t *testing.T) {
	base := "制造业采购经理指数（PMI）为49.2%。非制造业商务活动指数为49.0%。综合PMI产出指数为49.3%。"
	p, err := ParsePMI("<p>"+base+"大、中、小型企业PMI分别为49.5%、49.7%和47.4%</p>", "国家统计局：2026年7月份采购经理指数")
	if err != nil || *p.Large != 49.5 || *p.Medium != 49.7 || *p.Small != 47.4 || p.Period != "2026-07" {
		t.Fatalf("combined %+v %v", p, err)
	}
	p, err = ParsePMI("<p>"+base+"大型企业PMI为50.1%；中、小型企业PMI分别为48.8%和47.9%</p>", "")
	if err != nil || *p.Large != 50.1 || *p.Medium != 48.8 || *p.Small != 47.9 {
		t.Fatalf("half %+v %v", p, err)
	}
	p, err = ParsePMI("<p>"+base+"大型企业PMI为50.1%；中型企业PMI为48.8%；小型企业PMI为47.9%</p>", "")
	if err != nil || *p.Large != 50.1 || *p.Medium != 48.8 || *p.Small != 47.9 {
		t.Fatalf("split %+v %v", p, err)
	}
	if _, err := ParsePMI("<p>非制造业商务活动指数为49.0%</p>", ""); err == nil {
		t.Fatal("缺主指标应报错")
	}
}

func TestSocialFinancingRejectsBadInput(t *testing.T) {
	if _, err := ParseSocialFinancingXLSX([]byte("not zip"), 2026); err == nil {
		t.Fatal("非 xlsx 应报错")
	}
	if _, err := ParseSocialFinancingXLSX(fixture(t, "pbc_sf.xlsx"), 2025); err == nil {
		t.Fatal("年份不符应无有效月份并报错")
	}
	if _, err := ParseChinaBond("<table></table>"); err == nil {
		t.Fatal("无表格应报错")
	}
}

func TestPlainAndSafeURL(t *testing.T) {
	if got := Plain("<b>你好</b>&amp; 世界  ", 0); got != "你好 & 世界" {
		t.Fatalf("plain=%q", got)
	}
	if got := Plain("一二三四五", 3); got != "一二三…" {
		t.Fatalf("truncate=%q", got)
	}
	for in, want := range map[string]string{"//stock.finance.sina.com.cn/x": "https://stock.finance.sina.com.cn/x", "javascript:alert(1)": "", "ftp://a/b": "", "http://a.b/c": "http://a.b/c"} {
		if got := SafeURL(in); got != want {
			t.Errorf("%q → %q want %q", in, got, want)
		}
	}
}
