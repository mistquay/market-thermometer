package backtest

import (
	"context"
	"fmt"
	"math"
	"slices"
)

type ScanAxis struct {
	Field  string    `json:"field"`
	Side   string    `json:"side,omitempty"`
	Rule   int       `json:"rule,omitempty"`
	Values []float64 `json:"values"`
}

type ScanCell struct {
	Return float64 `json:"return"`
	Sharpe float64 `json:"sharpe"`
	MaxDD  float64 `json:"maxDD"`
}

type ScanResult struct {
	Axes  []ScanAxis   `json:"axes"`
	Cells [][]ScanCell `json:"cells"`
}

const maxScanCombinations = 2000

func ScanCustom(ctx context.Context, pts []CustomSeriesPoint, spec CustomSpec, axes []ScanAxis) (ScanResult, error) {
	if len(axes) < 1 || len(axes) > 2 {
		return ScanResult{}, fmt.Errorf("请选择 1–2 个扫描参数")
	}
	if len(axes) == 2 && axes[0].Field == axes[1].Field && axes[0].Side == axes[1].Side && axes[0].Rule == axes[1].Rule {
		return ScanResult{}, fmt.Errorf("扫描参数须互不相同")
	}
	for _, a := range axes {
		if err := validateCustomScanAxis(spec, a); err != nil {
			return ScanResult{}, err
		}
	}
	combinations := len(axes[0].Values)
	if len(axes) == 2 {
		combinations *= len(axes[1].Values)
	}
	if combinations > maxScanCombinations {
		return ScanResult{}, fmt.Errorf("参数扫描最多支持 %d 组组合", maxScanCombinations)
	}
	out := ScanResult{Axes: axes}
	ys := []float64{0}
	if len(axes) == 2 {
		ys = axes[1].Values
	}
	for _, y := range ys {
		row := make([]ScanCell, 0, len(axes[0].Values))
		for _, x := range axes[0].Values {
			if err := ctx.Err(); err != nil {
				return ScanResult{}, err
			}
			next := copyScanSpec(spec)
			_ = applyScanValue(&next, axes[0], x)
			if len(axes) == 2 {
				_ = applyScanValue(&next, axes[1], y)
			}
			if err := ValidateCustomSpec(&next); err != nil {
				return ScanResult{}, err
			}
			m := RunCustom(pts, next).Summary
			if m.Days < 2 {
				return ScanResult{}, fmt.Errorf("扫描区间内有效行情不足两日")
			}
			row = append(row, ScanCell{Return: m.TotalRet, Sharpe: m.Sharpe, MaxDD: m.MaxDD})
		}
		out.Cells = append(out.Cells, row)
	}
	return out, nil
}

func validateScanValues(values []float64) error {
	if len(values) < 2 || len(values) > 12 {
		return fmt.Errorf("每个扫描参数须提供 2–12 个取值")
	}
	seen := map[float64]bool{}
	for _, v := range values {
		if seen[v] || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("扫描取值须为不同的有限数字")
		}
		seen[v] = true
	}
	return nil
}

func validateCustomScanAxis(spec CustomSpec, axis ScanAxis) error {
	if err := validateScanValues(axis.Values); err != nil {
		return err
	}
	for _, value := range axis.Values {
		copy := copyScanSpec(spec)
		if err := applyScanValue(&copy, axis, value); err != nil {
			return err
		}
		if err := ValidateCustomSpec(&copy); err != nil {
			return err
		}
	}
	return nil
}

func copyScanSpec(spec CustomSpec) CustomSpec {
	spec.BuyRules = slices.Clone(spec.BuyRules)
	spec.SellRules = slices.Clone(spec.SellRules)
	return spec
}

func applyScanValue(spec *CustomSpec, a ScanAxis, v float64) error {
	switch a.Field {
	case "stopLossPct", "takeProfitPct", "trailingPct":
		if v < 0 || v > 100 || a.Side != "" || a.Rule != 0 {
			return fmt.Errorf("止盈止损扫描取值须为 0–100")
		}
		switch a.Field {
		case "stopLossPct":
			spec.StopLossPct = v
		case "takeProfitPct":
			spec.TakeProfitPct = v
		case "trailingPct":
			spec.TrailingPct = v
		}
	case "param1", "param2", "value":
		var rules []CustomRule
		switch a.Side {
		case "buy":
			rules = spec.BuyRules
		case "sell":
			rules = spec.SellRules
		}
		if a.Rule < 0 || a.Rule >= len(rules) {
			return fmt.Errorf("扫描规则不存在")
		}
		if a.Field == "value" {
			rules[a.Rule].Value = v
			return nil
		}
		if v < 1 || v > 500 || math.Trunc(v) != v {
			return fmt.Errorf("规则周期扫描值须为 1–500 的整数")
		}
		if a.Field == "param1" {
			rules[a.Rule].Param1 = int(v)
		} else {
			rules[a.Rule].Param2 = int(v)
		}
	default:
		return fmt.Errorf("不支持的扫描参数")
	}
	return nil
}
