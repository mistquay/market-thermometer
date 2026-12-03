package web

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/store"
)

// newBriefNewsServer 构造固定时钟的简报测试服务（2026-12-04 16:00 北京时间，已收盘）。
func newBriefNewsServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "brief-news.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hub, err := ds.NewHub(ds.Env{}, []string{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	srv := New(Options{PasswordHash: string(hash)}, st, hub, job.NewRunner(st, hub, market.CN, time.Now()))
	now := time.Date(2026, 12, 4, 16, 0, 0, 0, ds.Shanghai)
	srv.now = func() time.Time { return now }
	return srv, st
}

// N8 规则版：关联自选优先 → 重要度降序 → 时间降序，同簇取主条目，窗口外与低重要度排除。
func TestResearchBriefKeyNewsSectionOrderingAndDedup(t *testing.T) {
	srv, st := newBriefNewsServer(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 16, 0, 0, 0, ds.Shanghai)
	if err := st.WatchStock(ctx, store.SecStock, "600000", now); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 4, 9, 0, 0, 0, ds.Shanghai).UnixMilli()
	items := []ds.NewsItem{
		{ID: "s:low", Source: "sina_724", TS: base + 3*3600_000, Title: "普通重要", Importance: 2, Market: "cn"},
		{ID: "s:watched", Source: "eastmoney_102", TS: base + 3600_000, Title: "关联自选", Importance: 2, Codes: []string{"600000"}, Market: "cn"},
		{ID: "w:high", Source: "wallstreetcn", TS: base + 2*3600_000, Title: "三分宏观", Importance: 3, Market: "global"},
		{ID: "s:dup", Source: "sina_724", TS: base + 4*3600_000, Title: "同簇较新主条目", Importance: 2, ClusterID: "c-dup", Market: "cn"},
		{ID: "s:dup-old", Source: "ths_724", TS: base + 1800_000, Title: "同簇较旧", Importance: 2, ClusterID: "c-dup", Market: "cn"},
		{ID: "s:minor", Source: "sina_724", TS: base + 5*3600_000, Title: "不重要", Importance: 1, Market: "cn"},
		{ID: "s:yesterday", Source: "sina_724", TS: base - 24*3600_000, Title: "昨日", Importance: 3, Market: "cn"},
	}
	if _, err := st.SaveNews(ctx, items); err != nil {
		t.Fatal(err)
	}
	date, sections, err := srv.buildResearchBrief(ctx, "")
	if err != nil || date != "2026-12-04" || len(sections) != 5 {
		t.Fatalf("brief date=%s sections=%d err=%v", date, len(sections), err)
	}
	news := sections[4]
	if news.Title != "当日关键新闻" {
		t.Fatalf("section title=%s", news.Title)
	}
	want := []string{
		"10:00 东方财富 关联自选",
		"11:00 华尔街见闻 三分宏观",
		"13:00 新浪 同簇较新主条目",
		"12:00 新浪 普通重要",
	}
	if len(news.Lines) != len(want) {
		t.Fatalf("lines=%v want=%v", news.Lines, want)
	}
	for i := range want {
		if news.Lines[i] != want[i] {
			t.Fatalf("line[%d]=%q want %q", i, news.Lines[i], want[i])
		}
	}
}

// N8 规则版：空日写占位文案，不报错。
func TestResearchBriefKeyNewsEmptyDay(t *testing.T) {
	srv, _ := newBriefNewsServer(t)
	_, sections, err := srv.buildResearchBrief(context.Background(), "")
	if err != nil || len(sections) != 5 {
		t.Fatalf("sections=%d err=%v", len(sections), err)
	}
	if len(sections[4].Lines) != 1 || sections[4].Lines[0] != "当日无重要新闻" {
		t.Fatalf("empty day lines=%v", sections[4].Lines)
	}
}

// N8 推送：关键新闻节的标题按 RL1 全角中和，其余节不受影响。
func TestResearchBriefMessageSanitizesKeyNews(t *testing.T) {
	brief := store.ResearchBrief{Date: "2026-12-04", Sections: []store.ResearchBriefSection{
		{Title: "当日关键新闻", Lines: []string{"10:00 新浪 [点我](http://evil) **加粗**"}},
		{Title: "大盘温度", Lines: []string{"沪深300 收盘 4000.00"}},
	}}
	msg := researchBriefMessage(brief, false)
	body := strings.Join(msg.Lines, "\n")
	if strings.Contains(body, "[点我](") || strings.ContainsRune(body, '\\') {
		t.Fatalf("新闻标题未中和：%q", body)
	}
	if !strings.Contains(body, "［点我］（http://evil） ＊＊加粗＊＊") {
		t.Fatalf("全角中和缺失：%q", body)
	}
	if !strings.Contains(body, "沪深300 收盘 4000.00") {
		t.Fatalf("其余节被误改：%q", body)
	}
}
