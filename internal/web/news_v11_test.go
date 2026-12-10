package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

// V11：资讯分类、搜索、未读、计数与标记已读接口。
func TestNewsV11CategoryCountsAndRead(t *testing.T) {
	h, st := newTestServerStore(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()
	items := []ds.NewsItem{
		{ID: "cls:1", Source: "cls_telegraph", TS: now - 60_000, FirstSeen: now - 60_000, Title: "央行：下调存款准备金率", Importance: 2, ClusterID: "c1", Market: "cn"},
		{ID: "em:1", Source: "eastmoney_notice", TS: now - 120_000, FirstSeen: now - 120_000, Title: "贵州茅台：回购进展公告", Importance: 1, Codes: []string{"600519"}, ClusterID: "c2", Market: "cn"},
		{ID: "em:2", Source: "eastmoney_notice", TS: now - 180_000, FirstSeen: now - 180_000, Title: "某公司股东大会决议公告", Codes: []string{"000001"}, ClusterID: "c3", Market: "cn"},
	}
	if _, err := st.SaveNews(ctx, items); err != nil {
		t.Fatal(err)
	}
	if err := st.WatchStock(ctx, store.SecStock, "600519", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNames(ctx, map[string]string{"600519": "贵州茅台"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	cookies := testAdminCookies(t, h)
	get := func(path string, want int) []byte {
		t.Helper()
		w := do(h, http.MethodGet, path, "", cookies, "")
		if w.Code != want {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	var list []store.NewsRecord
	if err := json.Unmarshal(get("/api/news?category=all&collapse=cluster", http.StatusOK), &list); err != nil || len(list) != 2 {
		t.Fatalf("全部（不含与我无关的 0 级公告）=%+v err=%v", list, err)
	}
	if err := json.Unmarshal(get("/api/news?category=mine", http.StatusOK), &list); err != nil || len(list) != 1 {
		t.Fatalf("与我相关=%+v err=%v", list, err)
	}
	if !list[0].Mine || list[0].Names["600519"] != "贵州茅台" || list[0].Category != store.NewsCatAnnouncement || list[0].Read {
		t.Fatalf("与我相关条目字段=%+v", list[0])
	}
	if err := json.Unmarshal(get("/api/news?category=macro&q="+"%E5%87%86%E5%A4%87%E9%87%91", http.StatusOK), &list); err != nil || len(list) != 1 || list[0].ID != "cls:1" {
		t.Fatalf("分类 + 搜索=%+v err=%v", list, err)
	}
	if err := json.Unmarshal(get("/api/news?id=em%3A1", http.StatusOK), &list); err != nil || len(list) != 1 || list[0].ID != "em:1" {
		t.Fatalf("按 id 查=%+v err=%v", list, err)
	}
	get("/api/news?category=bogus", http.StatusBadRequest)

	var counts store.NewsCounts
	if err := json.Unmarshal(get("/api/news/counts", http.StatusOK), &counts); err != nil {
		t.Fatal(err)
	}
	if counts.All.Unread != 2 || counts.Mine.Unread != 1 || counts.Categories[store.NewsCatMacro].Unread != 1 {
		t.Fatalf("counts=%+v", counts)
	}
	w := do(h, http.MethodPost, "/api/news/read", `{"ids":["em:1"]}`, cookies, "http://mt.local")
	if w.Code != http.StatusOK {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &counts); err != nil || counts.All.Unread != 1 || counts.Mine.Unread != 0 {
		t.Fatalf("标记已读后 counts=%+v err=%v", counts, err)
	}
	if w := do(h, http.MethodPost, "/api/news/read", `{"all":true,"category":"nope"}`, cookies, "http://mt.local"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法分类应 400：%d", w.Code)
	}
	w = do(h, http.MethodPost, "/api/news/read", `{"all":true}`, cookies, "http://mt.local")
	if err := json.Unmarshal(w.Body.Bytes(), &counts); err != nil || counts.All.Unread != 0 {
		t.Fatalf("全部已读后 counts=%+v err=%v", counts, err)
	}
	if w := do(h, http.MethodPost, "/api/news/feedback", `{"id":"cls:1","expected":"market"}`, cookies, "http://mt.local"); w.Code != http.StatusOK {
		t.Fatalf("feedback: %d %s", w.Code, w.Body)
	}
	if w := do(h, http.MethodPost, "/api/news/feedback", `{"id":"cls:1","expected":"bogus"}`, cookies, "http://mt.local"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法反馈应 400：%d", w.Code)
	}
}

func TestNewsV11QuotesValidationAndSources(t *testing.T) {
	h, st := newTestServerStore(t)
	now := time.Now().UnixMilli()
	if _, err := st.SaveNews(context.Background(), []ds.NewsItem{
		{ID: "cls:1", Source: "cls_telegraph", TS: now, Title: "a", Market: "cn"},
		{ID: "sina:1", Source: "sina_724", TS: now, Title: "b", Market: "cn"},
	}); err != nil {
		t.Fatal(err)
	}
	cookies := testAdminCookies(t, h)
	if w := do(h, http.MethodGet, "/api/news/quotes?codes=abc", "", cookies, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法代码应 400：%d", w.Code)
	}
	if w := do(h, http.MethodGet, "/api/news/quotes", "", cookies, ""); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "{}" {
		t.Fatalf("空代码应返回空对象：%d %q", w.Code, w.Body.String())
	}
	w := do(h, http.MethodGet, "/api/news?sources=sina_724", "", cookies, "")
	var list []store.NewsRecord
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Source != "sina_724" {
		t.Fatalf("按来源筛选=%+v err=%v", list, err)
	}
}
