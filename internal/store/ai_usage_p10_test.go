package store

import (
	"sync"
	"testing"
	"time"
)

func TestConsumeAIUsageStopsAtLimitUnderConcurrency(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	var wg sync.WaitGroup
	var mu sync.Mutex
	granted := 0
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok, err := st.ConsumeAIUsage(ctx, "2026-12-06", "chat", 5); err == nil && ok {
				mu.Lock()
				granted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if used, _ := st.AIUsage(ctx, "2026-12-06", "chat"); granted != 5 || used != 5 {
		t.Fatalf("granted=%d used=%d", granted, used)
	}
	if _, ok, _ := st.ConsumeAIUsage(ctx, "2026-12-07", "chat", 5); !ok {
		t.Fatal("new day should reset the quota")
	}
}

func TestSearchNotesByKeywordAndTarget(t *testing.T) {
	st := openTestStore(t)
	ctx, now := t.Context(), time.Now()
	for _, n := range []ResearchNote{
		{Target: "stock:600519", Title: "茅台估值复盘", Content: "PE 分位 30%", Tags: "白酒"},
		{Target: "stock:000858", Title: "五粮液", Content: "渠道库存 100_% 测试", Tags: "白酒"},
		{Target: "general", Title: "宏观笔记", Content: "LPR 下调"},
	} {
		if _, err := st.SaveNote(ctx, n, now); err != nil {
			t.Fatal(err)
		}
	}
	check := func(keyword, target string, want int) {
		t.Helper()
		got, err := st.SearchNotes(ctx, keyword, target, 10)
		if err != nil || len(got) != want {
			t.Fatalf("SearchNotes(%q,%q) = %d err=%v", keyword, target, len(got), err)
		}
	}
	check("白酒", "", 2)
	check("白酒", "stock:600519", 1)
	check("lpr", "", 1)
	check("_%", "", 1) // 通配符按字面匹配
	check("%", "", 2)  // 「30%」与「100_%」
	check("", "", 3)
	check("不存在", "", 0)
}
