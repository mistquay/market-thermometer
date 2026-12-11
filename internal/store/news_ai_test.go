package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

// P10：摘要列幂等迁移（重开库不报错）；重复采集同一 id 不冲掉摘要；簇头读到同簇已有的摘要。
func TestNewsAIDigestSurvivesRefetchAndClusters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mt.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now().UnixMilli()
	a := ds.NewsItem{ID: "a:1", Source: "a", TS: now, Title: "央行降准", Content: "央行宣布降准 0.5 个百分点。", ClusterID: "c1", Importance: 3, Market: "cn"}
	b := ds.NewsItem{ID: "b:1", Source: "b", TS: now + 1000, Title: "央行降准（快讯）", ClusterID: "c1", Importance: 3, Market: "cn"}
	if _, err := st.SaveNews(ctx, []ds.NewsItem{a, b}); err != nil {
		t.Fatal(err)
	}
	if done, _ := st.NewsDigested(ctx, "b:1"); done {
		t.Fatal("没有摘要时不应算已摘要")
	}
	d := NewsAIDigest{Summary: "央行降准 0.5 个百分点", Direction: NewsDirUnsure, Evidence: "央行宣布降准 0.5 个百分点", NewsID: "a:1", At: now,
		Targets: []NewsAITarget{{Type: NewsTargetIndustry, Code: "881155", Name: "银行"}}}
	if err := st.SaveNewsAIDigest(ctx, "a:1", d, 0.4); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNewsAIDigest(ctx, "a:1", NewsAIDigest{Summary: "x", Direction: "暴涨"}, 0); err == nil {
		t.Fatal("非法方向应被拒绝")
	}
	// 同一 id 重新采集（正文变了、重要度不变）
	a.Content = "央行宣布降准 0.5 个百分点，释放资金约 1 万亿元。"
	if _, err := st.SaveNews(ctx, []ds.NewsItem{a}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = Open(path) // 迁移幂等
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.NewsByIDs(ctx, []string{"a:1"})
	if err != nil || len(got) != 1 || got[0].AI == nil || got[0].AI.Summary != d.Summary || got[0].LLMSentiment != NewsDirNeutral || len(got[0].LLMsectors) != 1 {
		t.Fatalf("重新采集后摘要丢失：%+v err=%v", got, err)
	}
	if done, _ := st.NewsDigested(ctx, "b:1"); !done {
		t.Fatal("同簇已有摘要应算已摘要")
	}
	head, err := st.News(ctx, NewsQuery{Collapse: "cluster", Limit: 10})
	if err != nil || len(head) != 1 || head[0].ID != "b:1" || head[0].AI == nil || head[0].AI.NewsID != "a:1" {
		t.Fatalf("簇头没读到同簇摘要：%+v err=%v", head, err)
	}
	if n, err := st.NewsMineUniverse(ctx); err != nil || n != 0 {
		t.Fatalf("universe = %d %v", n, err)
	}
}
