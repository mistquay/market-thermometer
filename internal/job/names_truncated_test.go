package job

import (
	"context"
	"slices"
	"testing"
	"time"

	"market-thermometer/internal/store"
)

// 通达信清单名称最多 16 个 GBK 字节：“沪深300ETF华泰柏瑞”会被截成“沪深300ETF华泰柏”。
// 占满 16 字节的名称换成全称：库里已有更长的全称就沿用，否则查腾讯报价；查不到或不是延长时保留原名。
func TestExpandTruncatedNames(t *testing.T) {
	now := time.Date(2026, 12, 11, 21, 0, 0, 0, time.UTC)
	r, st, _ := newFastSyncRunner(t, now, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := st.SaveNames(t.Context(), map[string]string{"159915": "创业板ETF易方达AB"}, now); err != nil {
		t.Fatal(err)
	}
	var asked []string
	r.fullNames = func(_ context.Context, codes []string) (map[string]string, error) {
		asked = append(asked, codes...)
		return map[string]string{"510300": "沪深300ETF华泰柏瑞", "588000": "另一个名字"}, nil
	}
	names := map[string]string{
		"510300": "沪深300ETF华泰柏", // 16 字节，被截断
		"159915": "创业板ETF易方达A",  // 16 字节，库里已有全称
		"588000": "科创创业人工智能",    // 16 字节，腾讯返回的不是它的延长
		"600519": "贵州茅台",
	}
	if n := r.expandTruncatedNames(t.Context(), names); n != 2 {
		t.Fatalf("expanded = %d, names = %v", n, names)
	}
	if names["510300"] != "沪深300ETF华泰柏瑞" || names["159915"] != "创业板ETF易方达AB" || names["588000"] != "科创创业人工智能" || names["600519"] != "贵州茅台" {
		t.Fatalf("names = %v", names)
	}
	if slices.Contains(asked, "159915") || slices.Contains(asked, "600519") || !slices.Contains(asked, "510300") {
		t.Fatalf("asked tencent for %v", asked)
	}
	// 之后通达信日线顺带的截断名称再写入，也不能把全称冲掉
	if err := st.SaveNames(t.Context(), names, now); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNames(t.Context(), map[string]string{"510300": "沪深300ETF华泰柏", "600519": "贵州茅台"}, now); err != nil {
		t.Fatal(err)
	}
	got, err := st.SecurityNames(t.Context(), []store.Security{{Kind: store.SecFund, Code: "510300"}})
	if err != nil || got[store.SecFund+":510300"] != "沪深300ETF华泰柏瑞" {
		t.Fatalf("full name overwritten by truncated one: %v %v", got, err)
	}
	if !store.LooksTruncated("沪深300ETF华泰柏") || store.LooksTruncated("贵州茅台") {
		t.Fatal("LooksTruncated")
	}
}
