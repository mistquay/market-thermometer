package main

import (
	"slices"
	"testing"

	"market-thermometer/internal/config"
)

// P9-B3：用户自定义过个股源列表时严格按其顺序，不把主动移除的源加回；
// 仍是出厂默认列表时，新启用的外部插件照常自动加入回退链。
func TestStockSourcePreferenceRespectsExplicitList(t *testing.T) {
	defaults := config.Default().Stocks.SourceList()
	extras := []string{"akshare_stock", "stockdb"}
	if got := stockSourcePreference([]string{"tencent"}, defaults, extras); !slices.Equal(got, []string{"tencent"}) {
		t.Fatalf("customized list = %v", got)
	}
	if got := stockSourcePreference([]string{"tdx", "tencent"}, defaults, extras); !slices.Equal(got, []string{"tdx", "tencent"}) {
		t.Fatalf("removed default source must stay removed: %v", got)
	}
	want := append(slices.Clone(defaults), "akshare_stock")
	if got := stockSourcePreference(defaults, defaults, extras); !slices.Equal(got, want) {
		t.Fatalf("default list should auto-append newly enabled external plugins: %v want %v", got, want)
	}
	if got := stockSourcePreference(nil, defaults, extras); !slices.Equal(got, extras) {
		t.Fatalf("empty list should fall back to active plugins: %v", got)
	}
	configured := []string{"tdx", "tencent"}
	got := stockSourcePreference(configured, defaults, extras)
	got[0] = "mutated"
	if configured[0] != "tdx" {
		t.Fatal("result must not alias the configured slice")
	}
}
