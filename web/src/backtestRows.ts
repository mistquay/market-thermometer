// 温度计回测里“算不出”的策略行（方案 11.4 / V5）：后端判定数据不足、且该策略整段都没持过仓
// （平均仓位 0、调仓 0 次、收益 0）时，它的 0% 不是真实结果，而是缺数据（例如缺 PE 时估值档未知）。
export type StrategyFigures = { totalRet: number; exposure: number; switches: number }

export function strategyLacksData(strategy: StrategyFigures | null | undefined, insufficient: boolean): boolean {
  if (!insufficient || !strategy) return false
  return strategy.exposure === 0 && strategy.switches === 0 && Math.abs(strategy.totalRet) < 1e-9
}
