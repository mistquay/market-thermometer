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

export function filterNewsItems(items, filter) {
  return items.filter(item => (!filter.market || item.market === filter.market) && (!filter.important || item.importance >= 2) && (!filter.watched || item.watched === true))
}

export function summaryRequestCursor(summary) { return summary.minFirstSeen > 0 ? `${summary.minFirstSeen - 1},` : undefined }

export function newsMarkerDate(ts, tradingDates) {
  const parts = new Intl.DateTimeFormat('en-US', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date(ts))
  const values = Object.fromEntries(parts.filter(part => part.type !== 'literal').map(part => [part.type, part.value]))
  const date = `${values.year}-${values.month}-${values.day}`
  return tradingDates.find(item => item >= date) ?? date
}
