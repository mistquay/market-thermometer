// 组合分析与母组合的展示文案（纯函数，node --test 见 portfolioView.test.mjs）。

const pct = (x: number) => `${(x * 100).toFixed(2)}%`

// 持仓贡献口径说明：买入持有为初始权重 × 区间收益；再平衡为逐日持仓 × 当日涨跌累计，并扣除交易成本后与总收益守恒。
export function contributionNote(r: { rebalances?: number; totalCost?: number } | null | undefined): string {
  if (!r || !r.rebalances) return '买入持有：贡献 = 初始权重 × 区间收益，合计等于组合总收益；期末权重因涨跌漂移'
  const cost = r.totalCost ? `，再减去累计交易成本 ${pct(r.totalCost)}` : ''
  return `再平衡：贡献 = 逐日（上一日持仓 × 当日涨跌）累计，各持仓贡献合计${cost}等于组合总收益`
}

// 校验贡献守恒：各项贡献之和 − 成本 与总收益的差（用于界面提示与测试）。
export function attributionGap(contributions: number[] | undefined, totalCost: number | undefined, totalRet: number): number {
  const sum = (contributions ?? []).reduce((acc, x) => acc + (Number.isFinite(x) ? x : 0), 0)
  return sum - (totalCost ?? 0) - totalRet
}
