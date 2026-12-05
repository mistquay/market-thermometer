package main

import (
	"slices"
	"testing"
)

// P9-B3：用户显式配置非空个股源列表时严格按其顺序，不把主动移除的内置源加回。
func TestStockSourcePreferenceRespectsExplicitList(t *testing.T) {
	active := []string{"tdx", "tencent", "eastmoney", "stockdb"}
	if got := stockSourcePreference([]string{"tencent"}, active); !slices.Equal(got, []string{"tencent"}) {
		t.Fatalf("explicit list = %v", got)
	}
	if got := stockSourcePreference(nil, active); !slices.Equal(got, active) {
		t.Fatalf("empty list should fall back to active plugins: %v", got)
	}
	configured := []string{"tdx", "tencent"}
	got := stockSourcePreference(configured, active)
	got[0] = "mutated"
	if configured[0] != "tdx" {
		t.Fatal("result must not alias the configured slice")
	}
}
