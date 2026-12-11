package store

import (
	"testing"
	"time"
)

func TestAIInsightCacheLookupPurgeAndUsage(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 11, 15, 30, 0, 0, time.UTC)
	old := AIInsightRecord{Kind: "market_brief", Subject: "cn", FactsHash: "h0", Mode: "ai", Text: "旧", Model: "m", TokensIn: 10, TokensOut: 5,
		CreatedAt: now.Add(-31 * 24 * time.Hour).UnixMilli()}
	if _, err := st.SaveAIInsight(ctx, old); err != nil {
		t.Fatal(err)
	}
	for _, rec := range []AIInsightRecord{
		{Kind: "market_brief", Subject: "cn", FactsHash: "h1", Mode: "ai", Text: "结论：A", Cites: `["F1"]`, Model: "m", TokensIn: 1200, TokensOut: 300, CreatedAt: now.Add(-time.Hour).UnixMilli()},
		{Kind: "market_brief", Subject: "cn", FactsHash: "h2", Mode: "rule", Fallback: "核对未通过", Model: "m", TokensIn: 1000, TokensOut: 200, Estimated: true, CreatedAt: now.UnixMilli()},
		{Kind: "stock_today", Subject: "600519", FactsHash: "h3", Mode: "ai", Text: "x", Model: "m", TokensIn: 500, TokensOut: 100, CreatedAt: now.UnixMilli()},
	} {
		if _, err := st.SaveAIInsight(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SaveAIInsight(ctx, AIInsightRecord{Kind: "x"}); err == nil {
		t.Fatal("empty subject/mode accepted")
	}
	// 30 天前的行在写入时被清理。
	if rec, err := st.LatestAIInsight(ctx, "market_brief", "cn", "h0"); err != nil || rec != nil {
		t.Fatalf("old row survived: %+v %v", rec, err)
	}
	rec, err := st.LatestAIInsight(ctx, "market_brief", "cn", "h1")
	if err != nil || rec == nil || rec.Text != "结论：A" || rec.Cites != `["F1"]` || rec.Facts != "[]" || rec.TokensIn != 1200 {
		t.Fatalf("by hash = %+v %v", rec, err)
	}
	latest, err := st.LatestAIInsight(ctx, "market_brief", "cn", "")
	if err != nil || latest == nil || latest.FactsHash != "h2" || latest.Mode != "rule" || !latest.Estimated {
		t.Fatalf("latest = %+v %v", latest, err)
	}
	if none, err := st.LatestAIInsight(ctx, "market_brief", "hk", ""); err != nil || none != nil {
		t.Fatalf("missing subject = %+v %v", none, err)
	}
	usage, err := st.AIInsightUsageSince(ctx, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if u := usage["market_brief"]; u.Calls != 2 || u.TokensIn != 2200 || u.TokensOut != 500 || !u.Estimated {
		t.Fatalf("usage = %+v", usage)
	}
	if u := usage["stock_today"]; u.Calls != 1 || u.Estimated {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestAIInsightLimitsAndUsageSince(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	if got, err := st.AIInsightLimits(ctx); err != nil || len(got) != 0 {
		t.Fatalf("limits = %v %v", got, err)
	}
	if err := st.SetAIInsightLimits(ctx, map[string]int{"market_brief": 3, "news_digest": 0}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetAIInsightLimits(ctx, map[string]int{"market_brief": 8}); err != nil {
		t.Fatal(err)
	}
	got, _ := st.AIInsightLimits(ctx)
	if got["market_brief"] != 8 || got["news_digest"] != 0 || len(got) != 2 {
		t.Fatalf("limits = %v", got)
	}
	for _, day := range []string{"2026-11-30", "2026-12-01", "2026-12-11"} {
		if _, _, err := st.ConsumeAIUsage(ctx, day, "insight:market_brief", 10); err != nil {
			t.Fatal(err)
		}
	}
	_, _, _ = st.ConsumeAIUsage(ctx, "2026-12-11", "chat", 10)
	since, err := st.AIUsageSince(ctx, "2026-12-01")
	if err != nil || since["insight:market_brief"] != 2 || since["chat"] != 1 {
		t.Fatalf("since = %v %v", since, err)
	}
}
