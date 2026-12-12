package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

// P10 / 决策 D4：样本不足 30 次只说累计次数；够了才说“方向对了 X%”。
func TestNewsAITrackText(t *testing.T) {
	if got := newsAITrackText(12, newsAIHorizon{Horizon: 5, N: 8}); got != "方向判断，尚无战绩（已累计 12 次）" {
		t.Fatalf("insufficient = %q", got)
	}
	rate := 0.5333
	if got := newsAITrackText(40, newsAIHorizon{Horizon: 5, N: 29, HitRate: &rate}); !strings.HasPrefix(got, "方向判断，尚无战绩（已累计 40 次）") {
		t.Fatalf("29 samples = %q", got)
	}
	if got := newsAITrackText(40, newsAIHorizon{Horizon: 5, N: 31, HitRate: &rate}); got != "这类判断过去 31 次，方向对了 53%（5 个交易日后相对行业的超额看）" {
		t.Fatalf("sufficient = %q", got)
	}
	if got := newsAITrackText(40, newsAIHorizon{Horizon: 5, N: 31}); !strings.Contains(got, "尚无战绩") {
		t.Fatalf("no hit rate = %q", got)
	}
}

func TestRankTodayTop(t *testing.T) {
	rec := func(id string, imp int, read bool, ts int64, dir string) store.NewsRecord {
		r := store.NewsRecord{NewsItem: ds.NewsItem{ID: id, Importance: imp, TS: ts}, Read: read}
		if dir != "" {
			r.AI = &store.NewsAIDigest{Summary: "s", Direction: dir}
		}
		return r
	}
	items := []store.NewsRecord{
		rec("old-urgent", 3, true, 1, ""),
		rec("new-normal", 1, false, 9, ""),
		rec("imp-read", 2, true, 8, ""),
		rec("imp-unread", 2, false, 2, ""),
		rec("imp-unread-dir", 2, false, 1, "利空"),
		rec("imp-unread-neutral", 2, false, 7, "中性"),
	}
	got := rankTodayTop(items, 3)
	ids := []string{}
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	if strings.Join(ids, ",") != "old-urgent,imp-unread-dir,imp-unread-neutral" {
		t.Fatalf("rank = %v", ids)
	}
	if len(items) != 6 || items[0].ID != "old-urgent" || items[1].ID != "new-normal" {
		t.Fatal("rankTodayTop must not reorder its input")
	}
}

func seedNewsAIItem(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := t.Context()
	if err := st.WatchStock(ctx, store.SecStock, "600000", time.Now()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	items := []ds.NewsItem{
		{ID: "n:1", Source: "sina_724", TS: now, Title: "浦发银行公告", Content: "浦发银行发布公告称回购股份。", Codes: []string{"600000"}, Importance: 2, Market: "cn"},
		{ID: "n:2", Source: "sina_724", TS: now - 1000, Title: "其他消息", Importance: 3, Market: "cn"},
	}
	if _, err := st.SaveNews(ctx, items); err != nil {
		t.Fatal(err)
	}
	d := store.NewsAIDigest{Summary: "浦发银行回购股份", Direction: store.NewsDirUp, Evidence: "浦发银行发布公告称回购股份", NewsID: "n:1", At: now,
		Targets: []store.NewsAITarget{{Type: store.NewsTargetStock, Code: "600000", Name: "浦发银行"}}}
	if err := st.SaveNewsAIDigest(ctx, "n:1", d, 0.6); err != nil {
		t.Fatal(err)
	}
}

func newsAIList(t *testing.T, h http.Handler, cookies []*http.Cookie, path string) []map[string]any {
	t.Helper()
	w := do(h, http.MethodGet, path, "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	var out []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// P10：没有模型（或开关没开）时，列表、个股资讯、“3 件事”都不返回 AI 摘要与方向，只留规则信息；状态接口说明原因。
func TestNewsAIGatedWithoutModel(t *testing.T) {
	h, cookies, st, _ := newChatServer(t, "", nil)
	setNewsLLMTags(t, st, true)
	seedNewsAIItem(t, st)
	for _, path := range []string{"/api/news?limit=10", "/api/securities/stock/600000/news"} {
		for _, item := range newsAIList(t, h, cookies, path) {
			if _, ok := item["ai"]; ok || item["llmSentiment"] != nil {
				t.Fatalf("%s leaked AI fields without model: %v", path, item)
			}
		}
	}
	status := getJSON(t, h, cookies, "/api/news/ai").(map[string]any)
	if status["enabled"] != false || status["configured"] != false || status["reason"] != newsAIReasonNoModel {
		t.Fatalf("status = %v", status)
	}
	track := status["track"].(map[string]any)
	if track["count"] != 0.0 || track["text"] != "方向判断，尚无战绩（已累计 0 次）" || len(track["horizons"].([]any)) != 3 {
		t.Fatalf("track = %v", track)
	}
	top := getJSON(t, h, cookies, "/api/news/today-top").(map[string]any)
	items := top["items"].([]any)
	if top["watching"] != 1.0 || top["total"] != 1.0 || len(items) != 1 {
		t.Fatalf("today-top = %v", top)
	}
	if first := items[0].(map[string]any); first["id"] != "n:1" || first["ai"] != nil {
		t.Fatalf("today-top item = %v", first)
	}
}

// P10：模型已配置且开关打开时返回 AI 摘要；关掉开关后同一接口立刻退回规则信息（看当前状态，不看库里存过什么）。
func TestNewsAIShownWhenEnabled(t *testing.T) {
	h, cookies, st, _ := newChatServer(t, "http://127.0.0.1:9", nil)
	setNewsLLMTags(t, st, true)
	seedNewsAIItem(t, st)
	byID := map[string]map[string]any{}
	for _, item := range newsAIList(t, h, cookies, "/api/news?limit=10") {
		byID[item["id"].(string)] = item
	}
	ai, _ := byID["n:1"]["ai"].(map[string]any)
	if ai == nil || ai["direction"] != "利好" || ai["evidence"] != "浦发银行发布公告称回购股份" || byID["n:1"]["llmSentiment"] != "利好" {
		t.Fatalf("enabled item = %v", byID["n:1"])
	}
	if status := getJSON(t, h, cookies, "/api/news/ai").(map[string]any); status["enabled"] != true || status["reason"] != nil {
		t.Fatalf("status = %v", status)
	}
	setNewsLLMTags(t, st, false)
	for _, item := range newsAIList(t, h, cookies, "/api/news?limit=10") {
		if _, ok := item["ai"]; ok {
			t.Fatalf("switch off still shows AI: %v", item)
		}
	}
	if status := getJSON(t, h, cookies, "/api/news/ai").(map[string]any); status["reason"] != newsAIReasonOff {
		t.Fatalf("status = %v", status)
	}
}

func setNewsLLMTags(t *testing.T, st *store.Store, on bool) {
	t.Helper()
	cfg := config.Default()
	cfg.News.LLMTags = on
	if err := st.SaveAppConfig(t.Context(), cfg, "test", time.Now()); err != nil {
		t.Fatal(err)
	}
}

// v4 P18（复评 P2-8）：同一事件两种标题（没聚成一簇）只占一件事，空出的位置往后补；同一只股票的另一件事不合并。
func TestRankTodayTopMergesSameEventAcrossClusters(t *testing.T) {
	base := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC).UnixMilli()
	rec := func(id, cluster, source, title string, ts int64, codes ...string) store.NewsRecord {
		return store.NewsRecord{NewsItem: ds.NewsItem{ID: id, ClusterID: cluster, Source: source, Title: title, TS: ts, Importance: 3, Codes: codes}}
	}
	items := []store.NewsRecord{
		rec("em", "news:9980", "eastmoney_102", "宁德时代：控股股东拟无偿捐赠150万股A股无限售流通股 将全部注入“曾毓群教育基金”", base+137_000, "300750"),
		rec("cls", "news:5f53", "cls_telegraph", "宁德时代：控股股东拟无偿捐赠150万股A股股票全部注入“曾毓群教育基金” 按收盘价计对应市值约3亿元", base, "300750"),
		rec("div", "news:70e9", "eastmoney_102", "贵州茅台：2026年中期每股派现25.6元 股权登记日为12月17日", base-3_000_000, "600519"),
		rec("catl2", "news:aaaa", "sina_724", "宁德时代：与某车企签订五年电池长期供货协议", base-4_000_000, "300750"),
	}
	got := rankTodayTop(items, 3)
	ids := []string{}
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	if strings.Join(ids, ",") != "em,div,catl2" {
		t.Fatalf("today top = %v", ids)
	}
	if strings.Join(got[0].Sources, ",") != "eastmoney_102,cls_telegraph" {
		t.Fatalf("merged sources = %v", got[0].Sources)
	}
	if s := titleSimilarity(items[0].Title, items[1].Title); s < newsSameEventSimilarity {
		t.Fatalf("same event similarity = %.2f", s)
	}
	if s := titleSimilarity(items[0].Title, items[3].Title); s >= newsSameEventSimilarity {
		t.Fatalf("different events on the same stock similarity = %.2f", s)
	}
	// 不同股票、标题再像也不合并；相隔超过 12 小时也不合并
	if sameNewsEvent(rec("a", "", "x", "某公司：控股股东拟无偿捐赠股份", base, "000001"), rec("b", "", "y", "某公司：控股股东拟无偿捐赠股份", base, "000002")) {
		t.Fatal("different codes must not merge")
	}
	if sameNewsEvent(rec("a", "", "x", "某公司：控股股东拟无偿捐赠股份", base, "000001"), rec("b", "", "y", "某公司：控股股东拟无偿捐赠股份", base-13*3600_000, "000001")) {
		t.Fatal("events 13 hours apart must not merge")
	}
}
