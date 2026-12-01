package engine

import (
	"math"

	"market-thermometer/internal/indicator"
)

func valuationScores(pe, bondY10 []float64, p Params) (erp, valuation []float64) {
	// 当日 PE 发布时间未知，策略估值统一使用 T-1，宏观 ERP 始终独立计算。
	pe, bondY10 = indicator.Shift(pe, 1), indicator.Shift(bondY10, 1)
	erp = nanSlice(len(pe))
	for i, value := range pe {
		if value > 0 {
			erp[i] = 1/value - bondY10[i]/100
		} else {
			pe[i] = math.NaN()
		}
	}
	switch p.ValuationMode {
	case ValuationNeutral:
		valuation = make([]float64, len(pe))
		for i := range valuation {
			valuation[i] = 50
		}
	case ValuationPE:
		valuation = indicator.RollingPct(pe, p.ValuationWindow, p.ValuationMinW)
	default:
		valuation = indicator.RollingPct(erp, p.ValuationWindow, p.ValuationMinW)
		for i := range valuation {
			valuation[i] = 100 - valuation[i]
		}
		if p.ValuationMode == ValuationBlend {
			pePct := indicator.RollingPct(pe, p.ValuationWindow, p.ValuationMinW)
			for i := range valuation {
				valuation[i] = (valuation[i] + pePct[i]) / 2
			}
		}
	}
	return erp, valuation
}
