package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestNewsStorageAndRetention(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "mt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	now := time.UnixMilli(2_000_000_000_000)
	items := []ds.NewsItem{
		{ID: "s:a", Source: "sina_724", TS: now.Add(-8 * 24 * time.Hour).UnixMilli(), Title: "普通", Content: "正文", URL: "javascript:bad", Codes: []string{"sh600000"}, Market: "cn"},
		{ID: "s:b", Source: "sina_724", TS: now.Add(-30 * 24 * time.Hour).UnixMilli(), Title: "重要", Importance: 2, ClusterID: "cluster-1", Market: "cn"},
		{ID: "s:c", Source: "eastmoney_notice", TS: now.Add(-200 * 24 * time.Hour).UnixMilli(), Title: "公告", Market: "cn"},
		{ID: "o:b", Source: "okx_announce", TS: now.Add(-30 * 24 * time.Hour).UnixMilli(), Title: "同簇来源", ClusterID: "cluster-1", Market: "crypto"},
	}
	if _, err := st.SaveNews(ctx, items); err != nil {
		t.Fatal(err)
	}
	got, err := st.News(ctx, NewsQuery{Codes: []string{"sh600000"}, Limit: 10})
	if err != nil || len(got) != 1 || got[0].URL != "" {
		t.Fatalf("news query=%+v err=%v", got, err)
	}
	cluster, err := st.News(ctx, NewsQuery{MinImportance: 2, Limit: 10})
	if err != nil || len(cluster) != 1 || len(cluster[0].Sources) != 2 {
		t.Fatalf("cluster sources=%+v err=%v", cluster, err)
	}
	deleted, err := st.CleanupNews(ctx, now, DefaultNewsRetention(), 1)
	if err != nil || deleted != 1 {
		t.Fatalf("deleted=%d err=%v", deleted, err)
	}
	left, err := st.News(ctx, NewsQuery{Limit: 20})
	if err != nil || len(left) != 3 {
		t.Fatalf("remaining=%d err=%v", len(left), err)
	}
}
