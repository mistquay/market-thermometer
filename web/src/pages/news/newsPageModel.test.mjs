import test from 'node:test'
import assert from 'node:assert/strict'
import { changeText, groupByTime, newsRouteHash, parseNewsRoute, stepSelection } from './newsPageModel.ts'

test('parseNewsRoute reads filters and falls back to mine or all', () => {
  assert.deepEqual(parseNewsRoute([], '', true), { category: 'mine', level: 0, unread: false, q: '', sources: [], id: '' })
  assert.equal(parseNewsRoute([], '', false).category, 'all')
  assert.equal(parseNewsRoute([], 'category=bogus', false).category, 'all')
  const state = parseNewsRoute(['cls:1'], 'category=macro&level=2&unread=1&q=%E9%99%8D%E5%87%86&sources=cls_telegraph,sina_724', true)
  assert.deepEqual(state, { category: 'macro', level: 2, unread: true, q: '降准', sources: ['cls_telegraph', 'sina_724'], id: 'cls:1' })
  assert.equal(parseNewsRoute([], 'level=9', true).level, 0)
})

test('newsRouteHash round-trips through parseNewsRoute', () => {
  const state = { category: 'announcement', level: 1, unread: true, q: '回购', sources: ['eastmoney_notice'], id: 'em:1' }
  const hash = newsRouteHash(state)
  assert.ok(hash.startsWith('#/news/em%3A1?'))
  const [path, query] = hash.slice(2).split('?')
  const rest = path.split('/').slice(1).map(decodeURIComponent)
  assert.deepEqual(parseNewsRoute(rest, query, false), state)
})

test('groupByTime buckets today by hour and older items by day (Beijing time)', () => {
  const now = Date.parse('2026-12-10T10:30:00+08:00')
  const items = [
    { id: 'a', ts: Date.parse('2026-12-10T10:21:00+08:00') },
    { id: 'b', ts: Date.parse('2026-12-10T10:05:00+08:00') },
    { id: 'c', ts: Date.parse('2026-12-10T09:58:00+08:00') },
    { id: 'd', ts: Date.parse('2026-12-09T23:10:00+08:00') },
    { id: 'e', ts: Date.parse('2026-12-08T08:00:00+08:00') },
  ]
  const groups = groupByTime(items, now)
  assert.deepEqual(groups.map(g => [g.label, g.items.map(i => i.id)]), [
    ['今天 10:00 以后', ['a', 'b']],
    ['今天 09:00 以后', ['c']],
    ['昨天', ['d']],
    ['12 月 8 日', ['e']],
  ])
})

test('stepSelection moves through the list and stops at the ends', () => {
  const ids = ['a', 'b', 'c']
  assert.equal(stepSelection(ids, '', 1), 'a')
  assert.equal(stepSelection(ids, '', -1), 'c')
  assert.equal(stepSelection(ids, 'a', 1), 'b')
  assert.equal(stepSelection(ids, 'c', 1), 'c')
  assert.equal(stepSelection(ids, 'a', -1), 'a')
  assert.equal(stepSelection([], 'a', 1), '')
})

test('changeText shows sign and arrow, not color only', () => {
  assert.equal(changeText(0.0261), '▲+2.61%')
  assert.equal(changeText(-0.0512), '▼−5.12%')
  assert.equal(changeText(0), '0.00%')
  assert.equal(changeText(Number.NaN), '')
})
