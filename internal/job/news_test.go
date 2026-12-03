package job

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

type countingNewsSource struct {
	name  string
	calls atomic.Int32
}

func (s *countingNewsSource) Name() string { return s.name }
func (s *countingNewsSource) Fetch(context.Context, string) ([]ds.NewsItem, string, error) {
	s.calls.Add(1)
	return []ds.NewsItem{{ID: s.name + ":1", Source: s.name, Title: s.name, TS: time.Now().UnixMilli()}}, "", nil
}

type fakeNewsSource struct {
	name  string
	items []ds.NewsItem
}

func (f fakeNewsSource) Name() string { return f.name }
func (f fakeNewsSource) Fetch(context.Context, string) ([]ds.NewsItem, string, error) {
	return f.items, "", nil
}

func TestNewsHubDedupAndImportance(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.UnixMilli(2_000_000_000_000)
	a := ds.NewsItem{ID: "a:1", Source: "a", TS: now.UnixMilli(), Title: "【央行】宣布降准", Codes: []string{"sh600000"}, Market: "cn"}
	b := a
	b.ID = "b:1"
	b.Source = "b"
	b.Title = "央行宣布降准"
	h := NewNewsHub(st, []ds.NewsSource{fakeNewsSource{"a", []ds.NewsItem{a}}, fakeNewsSource{"b", []ds.NewsItem{b}}})
	h.now = func() time.Time { return now }
	if _, err := h.FetchOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	items, err := st.News(context.Background(), store.NewsQuery{Limit: 10})
	if err != nil || len(items) != 2 {
		t.Fatalf("items=%d err=%v", len(items), err)
	}
	if items[0].ClusterID == "" || items[1].ClusterID != items[0].ClusterID {
		t.Fatalf("cluster mismatch %+v", items)
	}
	if items[0].Importance < 2 {
		t.Fatalf("importance=%d tags=%v", items[0].Importance, items[0].Tags)
	}
}

func TestNewsHubPublishesOnlyNewOrUpgradedItems(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.UnixMilli(2_000_000_000_000)
	item := ds.NewsItem{ID: "source:1", Source: "source", TS: now.UnixMilli(), Title: "普通消息", Market: "cn", FirstSeen: now.UnixMilli()}
	h := NewNewsHub(st, []ds.NewsSource{fakeNewsSource{name: "source", items: []ds.NewsItem{item}}})
	h.now = func() time.Time { return now }
	count := 0
	h.SetPublisher(func(ds.NewsItem) { count++ })
	if _, err := h.FetchOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.FetchOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("duplicate publishes=%d", count)
	}
	item.Importance = 2
	h.sources = []ds.NewsSource{fakeNewsSource{name: "source", items: []ds.NewsItem{item}}}
	if _, err := h.FetchOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("upgrade publishes=%d", count)
	}
}

func TestNewsTitleSimilarityUsesBigramsAndRejectsOppositeActions(t *testing.T) {
	if jaccard(normalizeNewsTitle("宣布下调存准"), normalizeNewsTitle("宣布上调存准")) >= 0.8 {
		t.Fatal("opposite policy actions must not be clustered")
	}
	if normalizeNewsTitle("快讯：央行降准") != normalizeNewsTitle("央行降准") {
		t.Fatalf("prefix was not removed: %q", normalizeNewsTitle("快讯：央行降准"))
	}
	if normalizeNewsTitle("A公司：回购进展公告") == normalizeNewsTitle("B公司：回购进展公告") {
		t.Fatal("different company prefixes must remain distinct")
	}
	if jaccard(normalizeNewsTitle("公司暂停回购"), normalizeNewsTitle("公司继续回购")) >= 0.8 {
		t.Fatal("negated actions must not be clustered")
	}
}

func TestNewsImportanceDoesNotTreatEveryCodeAsSecurityInterest(t *testing.T) {
	got, tags := scoreNews(ds.NewsItem{Title: "普通消息", Codes: []string{"600000"}}, nil, 1, false)
	if got != 0 || slices.Contains(tags, "reason:security") {
		t.Fatalf("ordinary code association should not add security importance: score=%d tags=%v", got, tags)
	}
	got, tags = scoreNews(ds.NewsItem{Title: "普通消息", Codes: []string{"600000"}}, nil, 1, true)
	if got != 1 || !slices.Contains(tags, "reason:security") {
		t.Fatalf("watched code association should add security importance: score=%d tags=%v", got, tags)
	}
}

func TestNewsTitleSimilarityUsesOverlapForDifferentLengths(t *testing.T) {
	if !titlesCluster("央行宣布降息并扩大", "央行宣布降息", nil, nil) {
		t.Fatal("short title should cluster when overlap coefficient and length ratio pass")
	}
	if titlesCluster("中国平安补充流动资金公告", "中国中铁补充流动资金公告", []string{"601318"}, []string{"601390"}) {
		t.Fatal("different security codes must not cluster")
	}
}

func TestNewsHubBackfillsImportanceToExistingClusterMembers(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "importance-cluster.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.UnixMilli(2_000_000_000_000)
	if _, err := st.SaveNews(context.Background(), []ds.NewsItem{{ID: "old:1", Source: "a", TS: now.UnixMilli(), FirstSeen: now.UnixMilli(), Title: "央行降息", ClusterID: "cluster-a", Market: "cn"}}); err != nil {
		t.Fatal(err)
	}
	h := NewNewsHub(st, nil)
	h.now = func() time.Time { return now }
	prepared := h.prepare(context.Background(), []ds.NewsItem{{ID: "new:1", Source: "b", TS: now.UnixMilli(), FirstSeen: now.UnixMilli(), Title: "央行降息", Importance: 2, ClusterID: "", Market: "cn"}})
	found := false
	for _, item := range prepared {
		if item.ID == "old:1" && item.Importance >= 2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("existing cluster member was not upgraded: %+v", prepared)
	}
}

func TestNewsInterestErrorsDoNotCacheEmptySet(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "interest-error.db"))
	if err != nil {
		t.Fatal(err)
	}
	h := NewNewsHub(st, nil)
	_ = st.Close()
	got := h.interestedCodes(context.Background())
	if len(got) != 0 || h.interest != nil || !h.interestAt.IsZero() {
		t.Fatalf("failed lookup cached empty interest: got=%v interest=%v at=%v", got, h.interest, h.interestAt)
	}
}

func TestNewsReportsExposeConfiguredUnknownSource(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "reports.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := NewNewsHub(st, nil)
	h.SetConfiguredSources([]string{"missing_source"})
	reports := h.Reports()
	if len(reports) != 1 || reports[0].Source != "missing_source" || reports[0].Error == "" {
		t.Fatalf("reports=%+v", reports)
	}
}

func TestEastmoneyColumnsShareOneNewsSourceFamily(t *testing.T) {
	if sourceFamily("eastmoney_101") != sourceFamily("eastmoney_102") {
		t.Fatal("eastmoney columns must not count as independent sources")
	}
}

func TestNewsHubReconfigureStopsOldSourceAndStartsNewSource(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	oldSource := &countingNewsSource{name: "old"}
	newSource := &countingNewsSource{name: "new"}
	h := NewNewsHub(st, []ds.NewsSource{oldSource})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	deadline := time.After(2 * time.Second)
	for oldSource.calls.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("old source did not start")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	h.Reconfigure([]ds.NewsSource{newSource})
	deadline = time.After(2 * time.Second)
	for newSource.calls.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("new source did not start after reconfigure")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	oldCalls := oldSource.calls.Load()
	time.Sleep(100 * time.Millisecond)
	if oldSource.calls.Load() != oldCalls {
		t.Fatalf("old source continued after reconfigure: %d -> %d", oldCalls, oldSource.calls.Load())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("NewsHub did not stop")
	}
}

func TestNewsHubStartsAfterReconfigureFromDisabledSources(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	source := &countingNewsSource{name: "enabled"}
	h := NewNewsHub(st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	time.Sleep(30 * time.Millisecond)
	if got := source.calls.Load(); got != 0 {
		t.Fatalf("disabled hub fetched %d times", got)
	}
	h.Reconfigure([]ds.NewsSource{source})
	deadline := time.After(2 * time.Second)
	for source.calls.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("source did not start after reconfigure")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	h.Reconfigure(nil)
	oldCalls := source.calls.Load()
	time.Sleep(100 * time.Millisecond)
	if source.calls.Load() != oldCalls {
		t.Fatalf("source continued after disabling: %d -> %d", oldCalls, source.calls.Load())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("NewsHub did not stop")
	}
}

func TestNewsHubReconfigureGenerationsStopWithinTimeout(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "generation.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := NewNewsHub(st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	for i := 0; i < 5; i++ {
		source := &countingNewsSource{name: "generation"}
		h.Reconfigure([]ds.NewsSource{source})
		h.Reconfigure(nil)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("NewsHub generation did not stop within timeout")
	}
}

func TestNewsHubCleanupUsesCurrentRetention(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cleanup.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.UnixMilli(2_000_000_000_000)
	old := ds.NewsItem{ID: "sina_724:old", Source: "sina_724", TS: now.Add(-10 * 24 * time.Hour).UnixMilli(), FirstSeen: now.Add(-10 * 24 * time.Hour).UnixMilli(), Title: "旧快讯", Market: "cn"}
	if _, err := st.SaveNews(context.Background(), []ds.NewsItem{old}); err != nil {
		t.Fatal(err)
	}
	h := NewNewsHub(st, nil)
	h.now = func() time.Time { return now }
	h.cleanupDelay = 5 * time.Millisecond
	h.cleanupEvery = 5 * time.Millisecond
	var mu sync.Mutex
	retention := store.NewsRetention{DefaultDays: 30, ImportantDays: 365, AnnouncementDays: 365}
	h.SetRetention(func() store.NewsRetention { mu.Lock(); defer mu.Unlock(); return retention })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	time.Sleep(40 * time.Millisecond)
	if items, _ := st.News(context.Background(), store.NewsQuery{Limit: 10}); len(items) != 1 {
		t.Fatalf("30 天保留期提前删除了条目：%d", len(items))
	}
	mu.Lock()
	retention = store.NewsRetention{DefaultDays: 7, ImportantDays: 365, AnnouncementDays: 365}
	mu.Unlock()
	deadline := time.After(2 * time.Second)
	for {
		items, _ := st.News(context.Background(), store.NewsQuery{Limit: 10})
		if len(items) == 0 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("清理没有使用缩短后的保留期")
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("NewsHub 清理循环未在超时内退出")
	}
}
