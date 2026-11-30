package ext

import (
	"context"
	"fmt"
	"math"

	"market-thermometer/internal/backtest"
)

type StrategyBar struct {
	Date   string  `json:"date"`
	Close  float64 `json:"close"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Volume float64 `json:"volume"`
}

func RunStrategy(ctx context.Context, name string, bars []StrategyBar, settings map[string]float64) ([]backtest.TargetPosition, error) {
	p := Get("strategy/" + name)
	if p == nil {
		return nil, fmt.Errorf("策略插件 %q 未安装", name)
	}
	if len(bars) == 0 || len(bars) > 50_000 {
		return nil, fmt.Errorf("策略插件一次须接收 1–50000 条行情")
	}
	var output struct {
		Positions []backtest.TargetPosition `json:"positions"`
	}
	if err := p.Call(ctx, "strategy.run", map[string]any{"bars": bars, "settings": settings}, &output); err != nil {
		return nil, unwrapRPC(err)
	}
	if len(output.Positions) != len(bars) {
		return nil, fmt.Errorf("策略插件须返回每个输入日期的目标仓位")
	}
	for i := range output.Positions {
		row := &output.Positions[i]
		if row.Date != bars[i].Date || row.Weight < 0 || row.Weight > 1 || math.IsNaN(row.Weight) || math.IsInf(row.Weight, 0) {
			return nil, fmt.Errorf("策略插件返回无效日期或仓位，第 %d 行", i+1)
		}
		row.Reason = truncate(row.Reason, 200)
	}
	return output.Positions, nil
}
