// WP-5 U4：模拟盘手工下单成功后的提示文案（纯函数，供 node --test 直接导入）。
// 新委托一律以 pending 入库，按提交日之后第一个交易日的收盘价撮合（见 docs/sim.md）。

export type SimOrderNoticeInput = { ids: number[]; code: string; name?: string; side: 'buy' | 'sell'; qty: number }

export function simOrderPlacedMessage({ ids, code, name, side, qty }: SimOrderNoticeInput): string {
  const target = [code, name?.trim()].filter(Boolean).join(' ')
  const head = ids.length ? `委托 #${ids.join('、#')} 已提交` : '委托已提交'
  return `${head}：${side === 'buy' ? '买入' : '卖出'} ${target} ${qty.toLocaleString('zh-CN')} 股 · 状态：待撮合（下一交易日按收盘价成交）`
}
