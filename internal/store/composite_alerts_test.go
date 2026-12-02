package store

import (
	"strings"
	"testing"
)

func TestCompositeAlertRejectsCloseMetricWithCryptoOrIndexPrice(t *testing.T) {
	for _, kind := range []string{"crypto", "index"} {
		alert := CompositeAlert{
			Name: "混合规则", Logic: "or", Conditions: []AlertCondition{
				{Kind: "stock", Code: "600519", Metric: "ma20", Op: "gte", Threshold: 100},
				{Kind: kind, Code: "BTCUSDT", Metric: "price", Op: "gte", Threshold: 1},
			},
		}
		if err := alert.Validate(); err == nil || !strings.Contains(err.Error(), "不能与加密或指数价格条件混用") {
			t.Fatalf("kind=%s validation error = %v", kind, err)
		}
	}
}

func TestCompositeAlertDailyEvaluationNoteForLegacyNoDailyCondition(t *testing.T) {
	alert := CompositeAlert{Conditions: []AlertCondition{{Kind: "stock", Code: "600519", Metric: "ma20"}, {Kind: "crypto", Code: "BTCUSDT", Metric: "price"}}}
	if got := alert.DailyEvaluationNote(); got == "" {
		t.Fatal("legacy unsupported condition should expose a daily evaluation note")
	}
}
