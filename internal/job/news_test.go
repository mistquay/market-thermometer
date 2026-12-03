package job

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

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

func TestEastmoneyColumnsShareOneNewsSourceFamily(t *testing.T) {
	if sourceFamily("eastmoney_101") != sourceFamily("eastmoney_102") {
		t.Fatal("eastmoney columns must not count as independent sources")
	}
}
