import test from 'node:test'
import assert from 'node:assert/strict'
import { defaultNewsPush, matchesNewsFilter, mergeNewsItems, needsServerRefill, newsCursor, newsLLMLabel, newsMarkerDate, newsQuery, olderCursor, planIngest, planRefillStep, readNewsPush, refillProgress, summaryRequestCursor, withNewsPush } from './newsLogic.ts'

const item = (id, ts, importance = 0, extra = {}) => ({ id, source: 'sina_724', ts, title: id, content: '', url: '', codes: [], tags: [], importance, clusterId: '', market: 'cn', firstSeen: ts, sources: [], ...extra })

test('mergeNewsItems deduplicates by id, reports upgrades and keeps 300 newest items', () => {
  const current = Array.from({ length: 300 }, (_, index) => item(`old-${index}`, index))
  const result = mergeNewsItems(current, [item('old-10', 1000, 2), item('new', 2000)], 300)
  assert.equal(result.items.length, 300)
  assert.equal(result.added.length, 1)
  assert.equal(result.upgraded.length, 1)
  assert.equal(result.items[0].id, 'new')
})

test('newsCursor advances shared firstSeen timestamps with id', () => {
  assert.deepEqual(newsCursor([item('a', 10), item('b', 10)]), { firstSeen: 10, id: 'b' })
  assert.equal(newsCursor([]), null)
})

test('olderCursor pages backwards from the oldest loaded item', () => {
  const items = [item('new', 300), item('mid', 200), item('old', 100)]
  assert.deepEqual(olderCursor(items), { ts: 100, id: 'old' })
  assert.equal(olderCursor([]), null)
  assert.deepEqual(olderCursor([item('only', 50)]), { ts: 50, id: 'only' })
})

test('matchesNewsFilter mirrors server market/importance/kind semantics', () => {
  const flashFilter = { market: '', important: false, watched: false, kind: 'flash' }
  const announcement = item('ann', 1, 0, { tags: ['announcement'] })
  const importantAnnouncement = item('ann2', 2, 2, { tags: ['announcement'] })
  const flash = item('flash', 3)
  assert.equal(matchesNewsFilter(flash, flashFilter), true)
  assert.equal(matchesNewsFilter(announcement, flashFilter), false)
  assert.equal(matchesNewsFilter(importantAnnouncement, flashFilter), true)
  assert.equal(matchesNewsFilter(announcement, { ...flashFilter, kind: 'announcement' }), true)
  assert.equal(matchesNewsFilter(flash, { ...flashFilter, kind: 'announcement' }), false)
  assert.equal(matchesNewsFilter(item('g', 4, 0, { market: 'global' }), { ...flashFilter, market: 'cn' }), false)
  assert.equal(matchesNewsFilter(flash, { ...flashFilter, important: true }), false)
  assert.equal(matchesNewsFilter(importantAnnouncement, { ...flashFilter, important: true }), true)
})

test('needsServerRefill defers watched and ordinary announcement events to REST', () => {
  const flashFilter = { market: '', important: false, watched: false, kind: 'flash' }
  const announcement = item('ann', 1, 0, { tags: ['announcement'] })
  assert.equal(needsServerRefill(announcement, flashFilter), true)
  assert.equal(needsServerRefill(item('ann2', 2, 2, { tags: ['announcement'] }), flashFilter), false)
  assert.equal(needsServerRefill(item('flash', 3), flashFilter), false)
  assert.equal(needsServerRefill(item('flash', 3), { ...flashFilter, watched: true }), true)
  assert.equal(needsServerRefill(announcement, { ...flashFilter, kind: 'announcement' }), false)
})

test('summary cursor starts before the reported firstSeen boundary', () => {
  assert.equal(summaryRequestCursor({ minFirstSeen: 100 }), '99,')
  assert.equal(summaryRequestCursor({ minFirstSeen: 0 }), undefined)
})

test('news marker dates use Shanghai time and align holidays to the next trading bar', () => {
  const midnightUTC = Date.UTC(2026, 11, 4, 0, 30)
  assert.equal(newsMarkerDate(midnightUTC, ['2026-12-04', '2026-12-07']), '2026-12-04')
  assert.equal(newsMarkerDate(Date.UTC(2026, 11, 5, 2), ['2026-12-07']), '2026-12-07')
  assert.equal(newsMarkerDate(Date.UTC(2026, 11, 8, 2), ['2026-12-04', '2026-12-07']), null)
})

test('planIngest counts only fresh ids and surfaces the newest importance-3 as critical', () => {
  const seen = new Set(['a'])
  const plan = planIngest([item('a', 10, 3), item('b', 20, 3), item('c', 30, 1)], seen, { countUnread: true })
  assert.deepEqual(plan.fresh.map(value => value.id), ['b', 'c'])
  assert.equal(plan.critical.id, 'b')
  assert.equal(plan.critical.importance, 3)
})

test('planIngest without countUnread reports fresh items but never a critical banner', () => {
  const plan = planIngest([item('x', 1, 3)], new Set(), { countUnread: false })
  assert.equal(plan.fresh.length, 1)
  assert.equal(plan.critical, null)
})

test('planIngest treats an already-seen id as an upgrade, not a fresh unread item', () => {
  const plan = planIngest([item('dup', 5, 3)], new Set(['dup']), { countUnread: true })
  assert.equal(plan.fresh.length, 0)
  assert.equal(plan.critical, null)
})

test('planIngest does not mutate the seen set; the caller marks ids once', () => {
  const seen = new Set()
  const incoming = [item('s', 1, 2)]
  const first = planIngest(incoming, seen, { countUnread: true })
  assert.equal(first.fresh.length, 1)
  assert.equal(seen.size, 0)
  for (const value of incoming) seen.add(value.id)
  const second = planIngest(incoming, seen, { countUnread: true })
  assert.equal(second.fresh.length, 0)
})

test('planRefillStep discards stale-generation results even for a full page', () => {
  assert.equal(planRefillStep({ stopped: false, generation: 1, currentGeneration: 2, count: 50 }), 'discard')
  assert.equal(planRefillStep({ stopped: false, generation: 1, currentGeneration: 1, count: 50 }), 'continue')
  assert.equal(planRefillStep({ stopped: false, generation: 1, currentGeneration: 1, count: 49 }), 'done')
  assert.equal(planRefillStep({ stopped: false, generation: 1, currentGeneration: 1, count: 0 }), 'done')
  assert.equal(planRefillStep({ stopped: true, generation: 1, currentGeneration: 1, count: 50 }), 'discard')
})

test('readNewsPush falls back to disabled defaults when the key is missing', () => {
  assert.deepEqual(readNewsPush({}), { enabled: false, minImportance: 3, watchedMinImportance: 2, quietStart: '', quietEnd: '' })
  assert.deepEqual(readNewsPush({ news: { enabled: true } }), defaultNewsPush)
  assert.deepEqual(readNewsPush({ news: { push: { enabled: true } } }), { ...defaultNewsPush, enabled: true })
})

test('withNewsPush preserves the rest of the news config and does not mutate input', () => {
  const cfg = { listen: '127.0.0.1:8080', news: { enabled: false, sources: [], retention: { defaultDays: 7 }, proxy: false } }
  const next = withNewsPush(cfg, { enabled: true, minImportance: 3, watchedMinImportance: 2, quietStart: '23:00', quietEnd: '07:00' })
  assert.equal(next.news.enabled, false)
  assert.deepEqual(next.news.sources, [])
  assert.deepEqual(next.news.retention, { defaultDays: 7 })
  assert.equal(next.news.proxy, false)
  assert.equal(next.listen, '127.0.0.1:8080')
  assert.equal(next.news.push.enabled, true)
  assert.equal(cfg.news.push, undefined)
})

// RL0a：查询串只编码一次，后端 URL.Query 解码一次即还原复合游标。
test('newsQuery encodes composite cursors exactly once', () => {
  const cursor = '1796316403567,wallstreetcn:3210143'
  const parsed = new URLSearchParams(newsQuery({ limit: 50, after: cursor, kind: 'flash', collapse: 'cluster' }))
  assert.equal(parsed.get('after'), cursor)
  assert.equal(parsed.get('limit'), '50')
  assert.equal(parsed.get('kind'), 'flash')
  assert.equal(new URLSearchParams(newsQuery({ before: cursor })).get('before'), cursor)
})

// 假服务端：镜像 store.News after 增量模式的 SQL 语义（(first_seen,id) 升序、字节比较）。
function fakeAfterServer(items, limit = 50) {
  const sorted = [...items].sort((a, b) => a.firstSeen - b.firstSeen || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
  let requests = 0
  return {
    get requests() { return requests },
    fetch(qs) {
      requests += 1
      const after = new URLSearchParams(qs).get('after')
      let rows = sorted
      if (after) {
        const [ts, id = ''] = after.split(',')
        rows = rows.filter(x => x.firstSeen > Number(ts) || (x.firstSeen === Number(ts) && x.id > id))
      }
      return rows.slice(0, limit)
    },
  }
}

test('refill pages 120 same-firstSeen colon ids in 3 pages without duplicates or gaps', () => {
  const items = Array.from({ length: 120 }, (_, i) => item(`wallstreetcn:${3210100 + i}`, 1796316403567))
  const server = fakeAfterServer(items)
  const seen = new Set()
  const collected = []
  let cursor = '1796316403560,'
  let pages = 0
  for (;;) {
    const data = server.fetch(newsQuery({ limit: 50, after: cursor, kind: 'flash', collapse: 'cluster' }))
    const freshCount = data.filter(x => !seen.has(x.id)).length
    for (const x of data) { seen.add(x.id); collected.push(x.id) }
    if (data.length < 50) break
    pages += 1
    const next = newsCursor(data)
    const nextCursor = next ? `${next.firstSeen},${next.id}` : ''
    if (refillProgress({ prevCursor: cursor, nextCursor, freshCount, pages }) === 'stop') break
    cursor = nextCursor
  }
  assert.equal(server.requests, 3)
  assert.equal(collected.length, 120)
  assert.equal(new Set(collected).size, 120)
})

test('refill guard stops the legacy double-encoded cursor after one repeated page', () => {
  const items = Array.from({ length: 120 }, (_, i) => item(`wallstreetcn:${3210100 + i}`, 1796316403567))
  const server = fakeAfterServer(items)
  const seen = new Set()
  let cursor = '1796316403560,'
  let pages = 0
  for (;;) {
    const data = server.fetch(newsQuery({ limit: 50, after: cursor }))
    const freshCount = data.filter(x => !seen.has(x.id)).length
    for (const x of data) seen.add(x.id)
    if (data.length < 50) break
    pages += 1
    const next = newsCursor(data)
    // 旧前端的双重编码：服务端解码一次后 id 含 %3A，':' > '%' 使同一页反复返回。
    const nextCursor = next ? `${next.firstSeen},${encodeURIComponent(next.id)}` : ''
    if (refillProgress({ prevCursor: cursor, nextCursor, freshCount, pages }) === 'stop') break
    cursor = nextCursor
  }
  assert.equal(server.requests, 2)
})

test('a single refill stops after 20 pages even when every page is full of new items', () => {
  const seen = new Set()
  let cursor = '0,'
  let pages = 0
  let requests = 0
  for (;;) {
    requests += 1
    const data = Array.from({ length: 50 }, (_, i) => item(`src:${requests}-${i}`, requests * 1000))
    const freshCount = data.filter(x => !seen.has(x.id)).length
    for (const x of data) seen.add(x.id)
    pages += 1
    const next = newsCursor(data)
    const nextCursor = `${next.firstSeen},${next.id}`
    if (refillProgress({ prevCursor: cursor, nextCursor, freshCount, pages }) === 'stop') break
    cursor = nextCursor
  }
  assert.equal(requests, 20)
})

test('refillProgress stops on unchanged cursor, empty cursor or zero fresh ids', () => {
  assert.equal(refillProgress({ prevCursor: '1,a', nextCursor: '1,a', freshCount: 50, pages: 1 }), 'stop')
  assert.equal(refillProgress({ prevCursor: '', nextCursor: '', freshCount: 50, pages: 1 }), 'stop')
  assert.equal(refillProgress({ prevCursor: '1,a', nextCursor: '2,b', freshCount: 0, pages: 1 }), 'stop')
  assert.equal(refillProgress({ prevCursor: '1,a', nextCursor: '2,b', freshCount: 50, pages: 19 }), 'continue')
  assert.equal(refillProgress({ prevCursor: '1,a', nextCursor: '2,b', freshCount: 50, pages: 20 }), 'stop')
})

test('older paging with before cursor keeps colon ids intact across shared timestamps', () => {
  const items = Array.from({ length: 120 }, (_, i) => item(`sina_724:${1000 + i}`, 5000))
  const sorted = [...items].sort((a, b) => b.ts - a.ts || (a.id < b.id ? 1 : a.id > b.id ? -1 : 0))
  const collected = []
  let cursor = null
  let requests = 0
  for (;;) {
    requests += 1
    let rows = sorted
    if (cursor) {
      const [ts, id] = new URLSearchParams(newsQuery({ limit: 50, before: `${cursor.ts},${cursor.id}` })).get('before').split(',')
      rows = rows.filter(x => x.ts < Number(ts) || (x.ts === Number(ts) && x.id < id))
    }
    const data = rows.slice(0, 50)
    collected.push(...data.map(x => x.id))
    if (data.length < 50) break
    cursor = olderCursor(data)
  }
  assert.equal(requests, 3)
  assert.equal(new Set(collected).size, 120)
})

// N8：LLM 标签小标签纯文本拼接，中性/缺失/非法字段不渲染。
test('newsLLMLabel renders sentiment with up to three sectors as plain text', () => {
  assert.equal(newsLLMLabel({ llmSentiment: '利好', llmSectors: ['银行', '地产'] }), '利好 · 银行 / 地产')
  assert.equal(newsLLMLabel({ llmSentiment: '利空', llmSectors: [] }), '利空')
  assert.equal(newsLLMLabel({ llmSentiment: '利好', llmSectors: ['一', '二', '三', '四'] }), '利好 · 一 / 二 / 三')
  assert.equal(newsLLMLabel({ llmSentiment: '利好', llmSectors: ['银行', 42, ''] }), '利好 · 银行')
  assert.equal(newsLLMLabel({ llmSentiment: '中性', llmSectors: ['银行'] }), '')
  assert.equal(newsLLMLabel({}), '')
  assert.equal(newsLLMLabel(null), '')
  assert.equal(newsLLMLabel({ llmSentiment: '<b>利好</b>' }), '')
})

test('newsHeadline splits bracketed headlines and drops repeated text', async () => {
  const { newsHeadline } = await import('./newsLogic.ts')
  assert.deepEqual(newsHeadline({ title: '【科强股份：完成首次回购】科强股份12月10日公告，已回购0.06%。', content: '【科强股份：完成首次回购】科强股份12月10日公告，已回购0.06%。' }), { headline: '科强股份：完成首次回购', body: '科强股份12月10日公告，已回购0.06%。' })
  assert.deepEqual(newsHeadline({ title: 'OPPO将推出独立相机', content: 'OPPO首席产品官刘作虎今日透露……' }), { headline: 'OPPO将推出独立相机', body: 'OPPO首席产品官刘作虎今日透露……' })
  assert.deepEqual(newsHeadline({ title: '同一句话', content: '同一句话' }), { headline: '同一句话', body: '' })
  assert.deepEqual(newsHeadline({ title: '', content: '只有正文' }), { headline: '只有正文', body: '' })
  assert.deepEqual(newsHeadline({ title: '标题', content: '标题。后面是正文' }), { headline: '标题', body: '后面是正文' })
})
