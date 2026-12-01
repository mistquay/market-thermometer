package job

import (
	"context"
	"fmt"

	"market-thermometer/internal/backtest"
)

func (r *Runner) RunStrategyDiagnostics(ctx context.Context, spec backtest.CustomSpec, config backtest.DiagnosticsConfig) (backtest.DiagnosticsResult, error) {
	if err := backtest.ValidateCustomSpec(&spec); err != nil {
		return backtest.DiagnosticsResult{}, err
	}
	if spec.Rotation != nil {
		universe, err := r.rotationUniverse(ctx, *spec.Rotation, true)
		if err != nil {
			return backtest.DiagnosticsResult{}, err
		}
		return backtest.RunRotationDiagnostics(ctx, universe, *spec.Rotation, config)
	}
	if spec.Plugin != "" {
		return backtest.DiagnosticsResult{}, fmt.Errorf("走步检验适用于可视化规则与轮动策略")
	}
	points, spec, err := r.customBacktestPoints(ctx, spec, true)
	if err != nil {
		return backtest.DiagnosticsResult{}, err
	}
	return backtest.RunCustomDiagnostics(ctx, points, spec, config)
}
