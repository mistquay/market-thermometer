package job

import (
	"testing"
	"time"

	"market-thermometer/internal/engine"
)

func TestMigrateDefaultPositionRule(t *testing.T) {
	now := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	st := openNamesStore(t)
	ctx := t.Context()
	if err := st.SaveParams(ctx, "方案C+昂贵卖顶（默认校准）", engine.LegacyCalibratedParams(), true, now); err != nil {
		t.Fatal(err)
	}
	switched, err := MigrateDefaultPositionRule(ctx, st, now)
	if err != nil || !switched {
		t.Fatalf("switched=%v err=%v", switched, err)
	}
	active, err := st.ActiveParams(ctx, now)
	if err != nil || active.Version() != engine.CalibratedParams().Version() || active.Position.Rule != engine.PositionRuleValuation {
		t.Fatalf("active = %+v err=%v", active.Position, err)
	}
	sets, _ := st.ListParams(ctx)
	if len(sets) != 2 {
		t.Fatalf("old set must be kept: %d sets", len(sets))
	}
	// 只检查一次：用户切回旧参数集后不会再被改掉
	if err := st.SaveParams(ctx, "方案C+昂贵卖顶（默认校准）", engine.LegacyCalibratedParams(), true, now); err != nil {
		t.Fatal(err)
	}
	if switched, err := MigrateDefaultPositionRule(ctx, st, now); err != nil || switched {
		t.Fatalf("second run switched=%v err=%v", switched, err)
	}
}

func TestMigrateDefaultPositionRuleKeepsCustomParams(t *testing.T) {
	now := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	st := openNamesStore(t)
	ctx := t.Context()
	custom := engine.LegacyCalibratedParams()
	custom.Position.Step = 0.3
	if err := st.SaveParams(ctx, "我的参数", custom, true, now); err != nil {
		t.Fatal(err)
	}
	if switched, err := MigrateDefaultPositionRule(ctx, st, now); err != nil || switched {
		t.Fatalf("custom params must be kept: switched=%v err=%v", switched, err)
	}
	if active, _ := st.ActiveParams(ctx, now); active.Version() != custom.Version() {
		t.Fatalf("active changed to %s", active.Version())
	}
}
