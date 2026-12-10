package web

import (
	"market-thermometer/internal/backtest"
	"market-thermometer/internal/store"
)

// seriesSufficiency 是自定义、轮动、母组合回测共用的样本判定（方案 11.4）：
// 少于 backtestMinDays 个交易日时，年化收益、回撤与夏普只是噪声。subject 是“标的”“组合”等白话主语。
func seriesSufficiency(days int, subject string) store.Sufficiency {
	switch {
	case days >= backtestMinDays:
		return store.Enough()
	case days == 0:
		return store.Lacking("所选区间里%s没有可用的日线，请先同步相关标的的历史行情", subject)
	default:
		return store.Lacking("所选区间里%s只有 %d 个交易日的日线，至少需要 %d 个（约 1 年）才能得出可靠的收益与回撤统计", subject, days, backtestMinDays)
	}
}

// 多因子截面回测：一期候选股少于持股数的 mfUniverseMultiple 倍时排序没有意义；这样的“有效期”至少要 mfMinPeriods 期。
const (
	mfUniverseMultiple = 2
	mfMinPeriods       = 12
)

// multiFactorSufficiency 判断多因子回测是否有足够的有效调仓期。候选股太少（通常是全市场日线还没回填）时，
// 净值几乎是一条直线，收益与回撤都是 0，不能当结论。
func multiFactorSufficiency(res backtest.MultiFactorResult) store.Sufficiency {
	need := max(1, res.Spec.TopN) * mfUniverseMultiple
	eligible, largest := 0, 0
	for _, rb := range res.Rebalances {
		largest = max(largest, rb.Universe)
		if rb.Universe >= need {
			eligible++
		}
	}
	if eligible >= mfMinPeriods {
		return seriesSufficiency(len(res.Dates), "回测")
	}
	if largest == 0 {
		return store.Lacking("每期都没有通过过滤的候选股（本地可能还没有全市场个股日线），需要至少 %d 期、每期不少于 %d 只候选", mfMinPeriods, need)
	}
	return store.Lacking("只有 %d 期调仓的候选股达到 %d 只（持股数的 %d 倍，单期最多 %d 只），至少需要 %d 期", eligible, need, mfUniverseMultiple, largest, mfMinPeriods)
}
