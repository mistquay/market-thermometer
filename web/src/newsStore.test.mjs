import test from 'node:test'
import assert from 'node:assert/strict'
import { matchesNewsFilter, mergeNewsItems, needsServerRefill, newsCursor, newsMarkerDate, olderCursor, summaryRequestCursor } from './newsLogic.mjs'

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
})
