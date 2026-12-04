package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/store"
)

var errTDXFail = errors.New("连接被拒")

// fakeTDXClient 是 web REST 测试用的假 TDX 监控客户端（不真连网络）。
type fakeTDXClient struct {
	flow    tdx.CapitalFlow
	flowErr error
	unusual []tdx.Unusual
	top     tdx.TopBoard
	topErr  error
}

func (f *fakeTDXClient) CapitalFlow(code string) (tdx.CapitalFlow, error) { return f.flow, f.flowErr }
func (f *fakeTDXClient) Unusual(market uint8, start, count uint32) ([]tdx.Unusual, error) {
	if int(start) >= len(f.unusual) {
		return nil, nil
	}
	end := min(int(start)+int(count), len(f.unusual))
	return f.unusual[start:end], nil
}
func (f *fakeTDXClient) TopBoard(size uint8) (tdx.TopBoard, error) { return f.top, f.topErr }
func (f *fakeTDXClient) Close() error                              { return nil }

func newTDXTestServer(t *testing.T, f tdx.MonitorClient) (http.Handler, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "tdx.db"))
	if err != nil {
		t.Fatal(err)
	}
	hub, err := ds.NewHub(ds.Env{}, []string{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	mon := job.NewTDXMonitor(st)
	mon.SetNewClient(func() (tdx.MonitorClient, error) { return f, nil })
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	h := New(Options{PasswordHash: string(hash), TDXMonitor: mon}, st, hub, job.NewRunner(st, hub, market.CN, time.Now())).Handler()
	t.Cleanup(func() { mon.Close(); st.Close() })
	return h, st
}

func TestTDXRoutesRequireAuth(t *testing.T) {
	h, _ := newTDXTestServer(t, &fakeTDXClient{})
	for _, path := range []string{"/api/tdx/capital-flow?code=600519", "/api/tdx/unusual", "/api/tdx/top-board?type=rise"} {
		if w := do(h, "GET", path, "", nil, ""); w.Code != http.StatusUnauthorized {
			t.Fatalf("%s 未登录应 401：%d", path, w.Code)
		}
	}
}

func TestTDXCapitalFlowREST(t *testing.T) {
	f := &fakeTDXClient{flow: tdx.CapitalFlow{TodayMainNetIn: 1000, FiveDaySuperNet: 500}}
	h, st := newTDXTestServer(t, f)
	cookies := testAdminCookies(t, h)
	// 非法 code → 400。
	if w := do(h, "GET", "/api/tdx/capital-flow?code=abc", "", cookies, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 code 应 400：%d", w.Code)
	}
	if w := do(h, "GET", "/api/tdx/capital-flow?code=512480", "", cookies, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("ETF code 应 400（仅个股）：%d", w.Code)
	}
	w := do(h, "GET", "/api/tdx/capital-flow?code=600519", "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("资金流应 200：%d %s", w.Code, w.Body)
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["available"] != true || resp["source"] != "tdx-mac" || resp["cached"] != false {
		t.Fatalf("首次应 available:true source:tdx-mac cached:false：%v", resp)
	}
	flow, _ := resp["flow"].(map[string]any)
	if flow["todayMainNetIn"] != float64(1000) || flow["fiveDaySuperNet"] != float64(500) {
		t.Fatalf("资金流字段错误：%v", flow)
	}
	if resp["asOf"] == nil || resp["asOf"] == float64(0) {
		t.Fatalf("应带 asOf：%v", resp)
	}
	// 第二次缓存命中。
	w2 := do(h, "GET", "/api/tdx/capital-flow?code=600519", "", cookies, "")
	var resp2 map[string]any
	json.Unmarshal(w2.Body.Bytes(), &resp2)
	if resp2["cached"] != true {
		t.Fatalf("第二次应 cached:true：%v", resp2)
	}
	_ = st
}

func TestTDXCapitalFlowFailureReturns200(t *testing.T) {
	f := &fakeTDXClient{flowErr: errTDXFail}
	h, _ := newTDXTestServer(t, f)
	cookies := testAdminCookies(t, h)
	w := do(h, "GET", "/api/tdx/capital-flow?code=600519", "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("失败应 HTTP 200：%d", w.Code)
	}
	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["available"] != false || resp["reason"] == "" || resp["reason"] == nil {
		t.Fatalf("失败应 available:false 带 reason：%v", resp)
	}
}

func TestTDXUnusualREST(t *testing.T) {
	f := &fakeTDXClient{unusual: []tdx.Unusual{{Code: "600519", Market: tdx.MarketSH, Time: "10:00:00", Desc: "封涨停板", Value: "1800.00/100", Type: 20}}}
	h, st := newTDXTestServer(t, f)
	if err := st.SaveNames(t.Context(), map[string]string{"600519": "贵州茅台"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	cookies := testAdminCookies(t, h)
	w := do(h, "GET", "/api/tdx/unusual?limit=50", "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("异动应 200：%d %s", w.Code, w.Body)
	}
	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["available"] != true || resp["source"] != "tdx-quote" {
		t.Fatalf("异动响应错误：%v", resp)
	}
	items, _ := resp["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("应有异动条目：%v", resp)
	}
	item, _ := items[0].(map[string]any)
	if item["code"] != "600519" || item["name"] != "贵州茅台" || item["desc"] != "封涨停板" || item["time"] != "10:00:00" {
		t.Fatalf("异动条目字段错误（名称应解析）：%v", item)
	}
}

func TestTDXTopBoardREST(t *testing.T) {
	f := &fakeTDXClient{top: tdx.TopBoard{
		Increase: []tdx.TopBoardItem{{Code: "600519", Market: tdx.MarketSH, Price: 1800, Value: 10}},
		Decrease: []tdx.TopBoardItem{{Code: "000001", Market: tdx.MarketSZ, Price: 10, Value: -5}},
	}}
	h, _ := newTDXTestServer(t, f)
	cookies := testAdminCookies(t, h)
	// 非法 type → 400。
	if w := do(h, "GET", "/api/tdx/top-board?type=bogus", "", cookies, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 type 应 400：%d", w.Code)
	}
	if w := do(h, "GET", "/api/tdx/top-board", "", cookies, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("缺 type 应 400：%d", w.Code)
	}
	w := do(h, "GET", "/api/tdx/top-board?type=rise&limit=20", "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("排行应 200：%d %s", w.Code, w.Body)
	}
	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["type"] != "rise" || resp["source"] != "tdx-quote" {
		t.Fatalf("排行响应错误：%v", resp)
	}
	items, _ := resp["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("涨幅榜应 1 条：%v", resp)
	}
	item, _ := items[0].(map[string]any)
	if item["code"] != "600519" || item["market"] != "sh" || item["value"] != float64(10) {
		t.Fatalf("排行条目字段错误：%v", item)
	}
	// fall 共享缓存。
	w2 := do(h, "GET", "/api/tdx/top-board?type=fall", "", cookies, "")
	var resp2 map[string]any
	json.Unmarshal(w2.Body.Bytes(), &resp2)
	items2, _ := resp2["items"].([]any)
	if len(items2) != 1 || items2[0].(map[string]any)["code"] != "000001" {
		t.Fatalf("跌幅榜映射错误：%v", resp2)
	}
}

func TestTDXMonitorNilReturnsUnavailable(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "tdx-nil.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hub, _ := ds.NewHub(ds.Env{}, []string{}, nil, nil)
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	h := New(Options{PasswordHash: string(hash)}, st, hub, job.NewRunner(st, hub, market.CN, time.Now())).Handler()
	cookies := testAdminCookies(t, h)
	w := do(h, "GET", "/api/tdx/capital-flow?code=600519", "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("监控未启用应 200：%d", w.Code)
	}
	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["available"] != false {
		t.Fatalf("监控未启用应 available:false：%v", resp)
	}
}
