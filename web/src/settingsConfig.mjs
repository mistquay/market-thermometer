// P9-B3：设置页配置合并的纯逻辑。所有分区保存都以「最新共享快照 + 本分区补丁」构造请求体，
// 避免多个 Tab / 卡片各自持有过期整份配置后 PUT 互相覆盖。

export const PERP_VENUES = ['okx', 'binance']
export const DEFAULT_PERP_SYMBOLS = ['BTCUSDT', 'ETHUSDT', 'SOLUSDT']

/** 在最新快照上只替换给定的顶层分区（浅合并一层）。 */
export function mergeConfigSection(latest, patch) {
  return { ...latest, ...patch }
}

/** ConfigPanel 只负责网络与基础字段：从草稿取这几个字段，其余一律来自最新快照。 */
export function withNetworkDraft(latest, draft) {
  return mergeConfigSection(latest, {
    httpProxy: draft.httpProxy,
    listen: draft.listen,
    backfillStart: draft.backfillStart,
    allowedHosts: parseList(draft.allowedHosts, false),
  })
}

/** 逗号/空白分隔的列表解析；upper=true 时统一大写。去重保序。 */
export function parseList(text, upper = true) {
  const items = String(text ?? '').split(/[,，\s]+/).map(item => item.trim()).filter(Boolean).map(item => (upper ? item.toUpperCase() : item))
  return [...new Set(items)]
}

/** 读取永续配置为表单状态（缺省关闭、OKX、主流三品种）。 */
export function readPerpForm(cfg) {
  const perp = cfg?.crypto?.perp
  const venues = (perp?.venues ?? []).filter(venue => PERP_VENUES.includes(venue))
  const symbols = perp?.symbols?.length ? perp.symbols : DEFAULT_PERP_SYMBOLS
  return { enabled: perp?.enabled === true, venues: venues.length ? venues : ['okx'], symbolsText: symbols.join(', ') }
}

/** 表单校验：启用时至少一个交易所与一个品种，品种须形如 BTCUSDT。返回错误文本或空串。 */
export function validatePerpForm(form) {
  if (!form.enabled) return ''
  if (!form.venues.length) return '至少选择一个交易所'
  const symbols = parseList(form.symbolsText)
  if (!symbols.length) return '至少填写一个永续品种'
  const bad = symbols.find(symbol => !/^[A-Z0-9]{2,20}USDT$/.test(symbol))
  return bad ? `品种「${bad}」格式不正确，应形如 BTCUSDT` : ''
}

/** 把永续表单合并进最新配置（保留 history/fundingDays/oi 等高级字段）。 */
export function withCryptoPerp(latest, form) {
  const current = latest.crypto?.perp ?? {}
  const venues = PERP_VENUES.filter(venue => form.venues.includes(venue))
  return mergeConfigSection(latest, {
    crypto: { ...latest.crypto, perp: { ...current, enabled: !!form.enabled, venues, symbols: parseList(form.symbolsText) } },
  })
}

/** 保存结果提示：热重载失败的 warning 优先，其次需重启项。 */
export function saveResultMessage(resp, okText) {
  const warnings = (resp?.warnings ?? []).filter(Boolean)
  if (warnings.length) return { level: 'error', text: warnings.join('；') }
  if (resp?.restartRequired) return { level: 'info', text: `${okText}；${(resp.restartKeys ?? []).join('、') || '部分设置'}将在重启后生效` }
  return { level: 'success', text: okText }
}
