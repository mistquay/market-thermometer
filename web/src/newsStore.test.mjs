import test from 'node:test'
import assert from 'node:assert/strict'
import { defaultNewsPush, matchesNewsFilter, mergeNewsItems, needsServerRefill, newsCursor, newsMarkerDate, olderCursor, planIngest, planRefillStep, readNewsPush, summaryRequestCursor, withNewsPush } from './newsLogic.mjs'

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
