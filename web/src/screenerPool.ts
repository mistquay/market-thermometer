// 选股样本池是否太小（方案 11.4 / V5）：全市场个股约 5000 只，本地只回填了几只时，
// “没有符合条件的证券”是缺数据，而不是筛选条件太严。只看场内基金时样本本来就少，不判。
export const SCREENER_MIN_POOL = 1000

export function screenerPoolTooThin(universe: number, fundOnly: boolean): boolean {
  return !fundOnly && universe > 0 && universe < SCREENER_MIN_POOL
}
