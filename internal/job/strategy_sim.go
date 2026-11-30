package job

import (
	"context"
	"fmt"
	"slices"
	"time"

	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/sim"
)

// PlanFromStrategy 计算指定策略的最新目标仓位，并复用普通模拟盘风控校验。
func (r *Runner) PlanFromStrategy(ctx context.Context, id int64, spec backtest.CustomSpec, now time.Time) (*RebalancePlan, string, error) {
	var date string
	var targets []sim.Target
	if spec.Rotation != nil {
		rotation := *spec.Rotation
		rotation.To = ""
		result, err := r.RunRotationBacktest(ctx, rotation, false)
		if err != nil {
			return nil, "", err
		}
		date = result.TargetDate
		var codes []string
		for code := range result.Target {
			codes = append(codes, code)
		}
		slices.Sort(codes)
		for _, code := range codes {
			if ds.KindOf(code) != ds.KindFund {
				return nil, "", fmt.Errorf("轮动目标 %s 为指数，请使用对应的场内 ETF 生成委托", code)
			}
			targets = append(targets, sim.Target{Code: code, Weight: result.Target[code]})
		}
	} else {
		spec.To = ""
		result, err := r.RunCustomBacktest(ctx, spec, false)
		if err != nil {
			return nil, "", err
		}
		if len(result.Position) == 0 {
			return nil, "", fmt.Errorf("策略缺少有效的历史仓位")
		}
		code := result.Spec.Target.Code
		if result.Spec.Target.Kind == "index" {
			code = "510300" // 沪深300单标的策略用沪深300ETF生成模拟委托。
		}
		date = result.To
		targets = []sim.Target{{Code: code, Weight: result.Position[len(result.Position)-1]}}
	}
	if date == "" {
		return nil, "", fmt.Errorf("策略尚无目标仓位")
	}
	plan, err := PlanRebalance(ctx, r.store, r.hub, r.mkt, id, targets, "按策略目标仓位调仓（"+date+"）", now)
	if err != nil {
		return nil, "", err
	}
	if len(plan.Orders) > 0 {
		if err := validateSimOrders(ctx, r.store, r.hub, r.mkt, id, slices.Clone(plan.Orders), "strategy", now); err != nil {
			return nil, "", err
		}
	} else {
		plan.Orders = []sim.Order{}
	}
	return plan, date, nil
}
