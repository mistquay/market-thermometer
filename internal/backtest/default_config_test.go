package backtest

import (
	"slices"
	"testing"

	"market-thermometer/internal/engine"
)

// DefaultConfig 默认下一交易日收盘成交（与前端默认一致），不传 execLag 的 API / MCP 调用不再拿到信号日收盘成交的乐观结果。
func TestDefaultConfigFillsAtNextClose(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.ExecLag != 1 {
		t.Fatalf("DefaultConfig().ExecLag = %d, want 1", cfg.ExecLag)
	}
	pts := []CustomSeriesPoint{{Date: "2026-11-24", Close: 9}, {Date: "2026-11-25", Close: 10}, {Date: "2026-11-26", Close: 20}, {Date: "2026-11-27", Close: 40}}
	var days []engine.Day
	for _, pt := range pts {
		days = append(days, engine.Day{Date: pt.Date, Close: pt.Close})
	}
	cfg.From = pts[0].Date
	result := Run(days, []engine.Event{{Date: pts[1].Date, Idx: 1, Type: engine.EvBuyDip, Close: 10}}, cfg)
	if strategy := result.Strategies[0]; !slices.Equal(strategy.Position, []float64{0, 0, 1, 1}) || strategy.TotalRet != 1 {
		t.Fatalf("default config should fill at next close: position=%v equity=%v", strategy.Position, strategy.Equity)
	}
}
