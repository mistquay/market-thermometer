// 模拟盘全局风控规则的表单转换与摘要（纯函数，node --test 见 simRisk.test.mjs）。

// 名单文本 → 6 位代码数组：支持逗号、空白、顿号、换行分隔，去重保序；返回 { codes, invalid }。
export function parseCodeList(text) {
  const codes = []
  const invalid = []
  for (const raw of String(text ?? '').split(/[\s,，、;；]+/)) {
    const code = raw.trim()
    if (!code) continue
    if (!/^\d{6}$/.test(code)) {
      if (!invalid.includes(code)) invalid.push(code)
      continue
    }
    if (!codes.includes(code)) codes.push(code)
  }
  return { codes, invalid }
}

export function formatCodeList(codes) {
  return (codes ?? []).join(', ')
}

// 生效规则的中文摘要；没有任何限制时返回空数组。
export function riskSummary(rules) {
  if (!rules) return []
  const out = []
  if (rules.halted) out.push(`已熔断${rules.haltReason ? `（${rules.haltReason}）` : ''}：暂停买入与自动跟单，仅允许人工卖出降仓`)
  if (rules.maxDailyBuy > 0) out.push(`单日买入 ≤ ${Number(rules.maxDailyBuy).toLocaleString('zh-CN')} 元`)
  if (rules.maxPositionPct > 0) out.push(`单标的持仓 ≤ 总资产 ${rules.maxPositionPct}%`)
  if (rules.maxDailyOrders > 0) out.push(`单日委托 ≤ ${rules.maxDailyOrders} 笔`)
  if (rules.whitelist?.length) out.push(`白名单 ${rules.whitelist.length} 只`)
  if (rules.blacklist?.length) out.push(`黑名单 ${rules.blacklist.length} 只`)
  if (rules.rejectST) out.push('禁止买入 ST / 退市整理股')
  return out
}

export const EMPTY_RISK_RULES = Object.freeze({ halted: false, maxDailyBuy: 0, maxPositionPct: 0, maxDailyOrders: 0, whitelist: [], blacklist: [], rejectST: false })
