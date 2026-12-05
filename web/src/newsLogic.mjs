export function mergeNewsItems(current, incoming, limit = 300) {
  const byID = new Map(current.map(item => [item.id, item]))
  const added = []
  const upgraded = []
  for (const item of incoming) {
    const previous = byID.get(item.id)
    if (!previous) added.push(item)
    else if (item.importance > previous.importance) upgraded.push(item)
    byID.set(item.id, item)
  }
  return { items: [...byID.values()].sort((a, b) => b.ts - a.ts || b.id.localeCompare(a.id)).slice(0, limit), added, upgraded }
}

export function newsCursor(items) {
  if (items.length === 0) return null
  const last = items[items.length - 1]
  return { firstSeen: last.firstSeen || last.ts, id: last.id }
}

export function olderCursor(items) {
  if (items.length === 0) return null
  const last = items[items.length - 1]
  return { ts: last.ts, id: last.id }
}

export function matchesNewsFilter(item, filter) {
  if (filter.market && item.market !== filter.market) return false
  if (filter.important && item.importance < 2) return false
  const announcement = item.tags.includes('announcement')
  if (filter.kind === 'announcement') return announcement
  return !announcement || item.importance >= 2
}

export function needsServerRefill(item, filter) {
  if (filter.watched) return true
  return filter.kind === 'flash' && item.tags.includes('announcement') && item.importance < 2
}

export function planIngest(incoming, seenIDs, { countUnread = false } = {}) {
  const fresh = incoming.filter(item => !seenIDs.has(item.id))
  let critical = null
  if (countUnread) {
    for (const item of fresh) if (item.importance === 3) critical = item
  }
  return { fresh, critical }
}

export function summaryRequestCursor(summary) { return summary.minFirstSeen > 0 ? `${summary.minFirstSeen - 1},` : undefined }

// planRefillStep 补拉循环的单步决策：筛选切换（generation 变化）或组件停止后，
// 进行中的旧筛选响应必须丢弃，不能写进新列表；满页继续翻页，短页结束。
export function planRefillStep({ stopped, generation, currentGeneration, count }) {
  if (stopped || generation !== currentGeneration) return 'discard'
  return count < 50 ? 'done' : 'continue'
}

// RL0a：请求查询串只由 URLSearchParams 编码一次，调用方不得再 encodeURIComponent，
// 否则后端 URL.Query 解码一次后 id 仍含 %3A，SQL 字节比较使游标永不前进。
export function newsQuery(opts = {}) {
  const q = new URLSearchParams()
  q.set('limit', String(opts.limit ?? 50))
  if (opts.since) q.set('since', String(opts.since))
  if (opts.after) q.set('after', opts.after)
  if (opts.before) q.set('before', opts.before)
  if (opts.market) q.set('market', opts.market)
  if (opts.minImportance) q.set('minImportance', String(opts.minImportance))
  if (opts.watched) q.set('watched', '1')
  if (opts.kind) q.set('kind', opts.kind)
  if (opts.collapse) q.set('collapse', opts.collapse)
  const codes = [...new Set((opts.codes ?? []).filter((code) => /^\d{6}$/.test(code)))].slice(0, 50)
  if (codes.length) q.set('codes', codes.join(','))
  return q.toString()
}

// 新闻来源链接只允许 http / https（新闻是不可信文本，禁止 javascript: 等伪协议）。
export function safeExternalURL(value) {
  return typeof value === 'string' && /^https?:\/\//i.test(value.trim()) ? value.trim() : ''
}

// 证券代码 → 看盘类别（场内基金前缀）。
export function newsCodeKind(code) {
  return /^(15|16|50|51|56|58)/.test(code) ? 'fund' : 'stock'
}

// RL0a 无进展保护：游标未前进、本页没有任何新 id、或达到单次补拉页数上限时立即结束。
export function refillProgress({ prevCursor, nextCursor, freshCount, pages, maxPages = 20 }) {
  if (!nextCursor || nextCursor === prevCursor || freshCount === 0 || pages >= maxPages) return 'stop'
  return 'continue'
}

// N7 突发新闻推送设置：旧配置没有 news.push 键时按默认值处理，绝不因此开启推送。
export const defaultNewsPush = { enabled: false, minImportance: 3, watchedMinImportance: 2, quietStart: '', quietEnd: '' }

export function readNewsPush(cfg) {
  return { ...defaultNewsPush, ...(cfg?.news?.push ?? {}) }
}

// withNewsPush 只替换 news.push，保留 news 其余字段与整个配置，避免整包保存时丢失 news 配置。
export function withNewsPush(cfg, push) {
  return { ...cfg, news: { ...cfg.news, push: { ...push } } }
}

export function newsMarkerDate(ts, tradingDates) {
  const parts = new Intl.DateTimeFormat('en-US', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date(ts))
  const values = Object.fromEntries(parts.filter(part => part.type !== 'literal').map(part => [part.type, part.value]))
  const date = `${values.year}-${values.month}-${values.day}`
  return tradingDates.find(item => item >= date) ?? null
}

// newsLLMLabel 把可选 LLM 标签拼成纯文本小标签（利好/利空 + 最多 3 个板块）；
// 中性、无标签或字段非法时返回空串，调用方不渲染。
export function newsLLMLabel(item) {
  const sentiment = item?.llmSentiment
  if (sentiment !== '利好' && sentiment !== '利空') return ''
  const sectors = Array.isArray(item.llmSectors)
    ? item.llmSectors.filter(s => typeof s === 'string' && s.trim() !== '').slice(0, 3)
    : []
  return sectors.length > 0 ? `${sentiment} · ${sectors.join(' / ')}` : sentiment
}
