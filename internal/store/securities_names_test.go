package store

import (
	"fmt"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestSecurityNamesBatchAndCache(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	if err := s.SaveNames(ctx, map[string]string{"600519": "贵州茅台", "510300": "沪深300ETF", "920000": "安徽凤凰", "000002": "  "}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceFundInfo(ctx, []ds.FundInfo{{Code: "000001", Name: "华夏成长混合"}}, now); err != nil {
		t.Fatal(err)
	}
	items := []Security{
		{Kind: SecStock, Code: "600519"}, {Kind: SecFund, Code: "510300"}, {Kind: SecStock, Code: "920000"},
		{Kind: SecOFund, Code: "000001"}, {Kind: SecStock, Code: "000001"}, {Kind: SecStock, Code: "000002"},
		{Kind: SecStock, Code: "600519"},
	}
	got, err := s.SecurityNames(ctx, items)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"stock:600519": "贵州茅台", "fund:510300": "沪深300ETF", "stock:920000": "安徽凤凰", "ofund:000001": "华夏成长混合"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	// 命中缓存后改名：SaveNames 使缓存失效，下一次立即读到新名称
	if err := s.SaveNames(ctx, map[string]string{"600519": "ST茅台", "000001": "平安银行"}, now); err != nil {
		t.Fatal(err)
	}
	got, err = s.SecurityNames(ctx, items)
	if err != nil {
		t.Fatal(err)
	}
	if got["stock:600519"] != "ST茅台" || got["stock:000001"] != "平安银行" || got["ofund:000001"] != "华夏成长混合" {
		t.Fatalf("after rename = %v", got)
	}
}

func TestSecurityNamesManyCodes(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	names := map[string]string{}
	var items []Security
	for i := range 1203 {
		code := fmt.Sprintf("6%05d", i)
		names[code] = "名称" + code
		items = append(items, Security{Kind: SecStock, Code: code})
	}
	if err := s.SaveNames(ctx, names, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := s.SecurityNames(ctx, items)
	if err != nil || len(got) != len(items) {
		t.Fatalf("len = %d, err = %v", len(got), err)
	}
}

func TestNameCacheDropsStalePut(t *testing.T) {
	var c nameCache
	now := time.Now()
	gen := c.generation()
	c.invalidate() // 查询期间名称被刷新
	c.put(gen, map[string]string{"stock:600519": "旧名"}, now)
	if _, ok := c.get("stock:600519", now); ok {
		t.Fatal("stale put should be dropped")
	}
	c.put(c.generation(), map[string]string{"stock:600519": "新名"}, now)
	if n, ok := c.get("stock:600519", now); !ok || n != "新名" {
		t.Fatalf("get = %q %v", n, ok)
	}
	if _, ok := c.get("stock:600519", now.Add(nameCacheTTL+time.Second)); ok {
		t.Fatal("expired entry should miss")
	}
}

func TestMissingNameCodes(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	now := time.Now()
	if err := s.UpsertStockList(ctx, []ds.Stock{{Code: "600519", Kind: ds.KindStock}, {Code: "600000", Kind: ds.KindStock}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.WatchStock(ctx, SecStock, "920000", now); err != nil {
		t.Fatal(err)
	}
	if err := s.WatchStock(ctx, SecOFund, "000001", now); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveNames(ctx, map[string]string{"600519": "贵州茅台"}, now); err != nil {
		t.Fatal(err)
	}
	got, err := s.MissingNameCodes(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[600000 920000]" {
		t.Fatalf("missing = %v", got)
	}
}
