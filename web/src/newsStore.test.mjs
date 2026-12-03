import test from 'node:test'
import assert from 'node:assert/strict'
import { filterNewsItems, mergeNewsItems, newsCursor, newsMarkerDate, olderCursor, summaryRequestCursor } from './newsLogic.mjs'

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

test('filterNewsItems applies market, importance and watched filters', () => {
  const items = [item('cn', 1, 2, { watched: true }), item('global', 2, 2, { market: 'global' }), item('plain', 3)]
  assert.deepEqual(filterNewsItems(items, { market: 'cn', important: true, watched: true }).map(value => value.id), ['cn'])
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
