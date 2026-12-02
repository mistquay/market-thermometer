package store

import (
	"strings"
	"testing"
	"time"
)

func TestCompositeAlertValidationAndSilence(t *testing.T) {
	a := CompositeAlert{Name: "复合条件", Logic: "and", Enabled: true, Conditions: []AlertCondition{{Kind: "stock", Code: "600000", Metric: "price", Op: "gte", Threshold: 10}, {Kind: "stock", Code: "600000", Metric: "rsi14", Op: "lte", Threshold: 30}}, CooldownMin: 10}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	if !a.CanTrigger(time.Now()) {
		t.Fatal("new alert should trigger")
	}
	a.MuteStart, a.MuteEnd = "23:00", "01:00"
	midnight := time.Date(2026, 12, 2, 0, 30, 0, 0, time.Local)
	if a.CanTrigger(midnight) {
		t.Fatal("alert should be muted across midnight")
	}
}

func TestCompositeAlertRejectsMalformedMuteTime(t *testing.T) {
	a := CompositeAlert{Name: "时间", Logic: "and", Conditions: []AlertCondition{{Kind: "stock", Code: "600000", Metric: "price", Op: "gte", Threshold: 10}, {Kind: "stock", Code: "600000", Metric: "price", Op: "gte", Threshold: 10}}, MuteStart: "9:00", MuteEnd: "10:00"}
	if err := a.Validate(); err == nil {
		t.Fatal("malformed mute time should be rejected")
	}
}

func TestCompositeAlertAllowsFactorRankWithoutData(t *testing.T) {
	a := CompositeAlert{Name: "因子排名", Logic: "and", Enabled: true, Conditions: []AlertCondition{
		{Kind: "stock", Code: "600000", Metric: "factor_rank", Op: "gte", Threshold: 80},
		{Kind: "stock", Code: "600000", Metric: "price", Op: "gte", Threshold: 10},
	}, CooldownMin: 10}
	if err := a.Validate(); err != nil {
		t.Fatalf("factor_rank condition should be creatable before a daily ranking exists: %v", err)
	}
}

func TestCompositeAlertRejectsFactorRankForFunds(t *testing.T) {
	a := CompositeAlert{Name: "基金因子排名", Logic: "and", Enabled: true, Conditions: []AlertCondition{
		{Kind: "fund", Code: "510300", Metric: "factor_rank", Op: "gte", Threshold: 80},
		{Kind: "fund", Code: "510300", Metric: "price", Op: "gte", Threshold: 10},
	}, CooldownMin: 10}
	if err := a.Validate(); err == nil {
		t.Fatal("factor_rank must be restricted to stocks")
	}
}

func TestCompositeAlertRejectsRealtimeCrossing(t *testing.T) {
	a := CompositeAlert{Name: "实时上穿", Logic: "and", Enabled: true, Conditions: []AlertCondition{
		{Kind: "stock", Code: "600000", Metric: "price", Op: "cross_up", Threshold: 10},
		{Kind: "stock", Code: "600000", Metric: "ma20", Op: "gte", Threshold: 10},
	}, CooldownMin: 10}
	if err := a.Validate(); err == nil {
		t.Fatal("realtime price crossing must be rejected")
	}
}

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
