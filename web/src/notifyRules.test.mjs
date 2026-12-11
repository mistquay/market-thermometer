import test from 'node:test'
import assert from 'node:assert/strict'
import {
  CATEGORY_GAP_MS, clusterKey, createLimiter, defaultNewsNotify, inQuietHours, notifyAllows, notifyTarget, planNotify, readNewsNotify,
  rememberSeen, securityNewsHref, sourceCount, toastSticky, withNewsNotify,
} from './notifyRules.ts'

// 与 internal/config/news_notify_test.go 的 TestNewsNotifyAllowsMatrix 一一对应：前后端阈值口径必须一致。
test('notifyAllows mirrors the Go threshold matrix', () => {
  const cases = [
    ['macro', 2, false, true],
    ['macro', 1, false, false],
    ['announcement', 2, false, true],
    ['industry', 2, false, false],
    ['industry', 3, false, true],
    ['industry', 2, true, true], // 与我相关降一级
    ['overseas', 1, true, true], // “与我相关”行 ≥一般
    ['crypto', 3, false, false],
    ['market', 3, false, true],
    ['', 3, false, true], // 未知分类按市场
    ['macro', 0, true, false],
  ]
  for (const [category, importance, mine, want] of cases) {
    assert.equal(notifyAllows(defaultNewsNotify, { id: 'x', category, importance, mine }), want, `${category}/${importance}/${mine}`)
  }
  const strict = { ...defaultNewsNotify, mineBoost: false, thresholds: { ...defaultNewsNotify.thresholds, mine: 0 } }
  assert.equal(notifyAllows(strict, { id: 'x', category: 'industry', importance: 2, mine: true }), false)
})

test('notifyAllows never pops intraday unusual-move flashes', () => {
  assert.equal(notifyAllows(defaultNewsNotify, { id: 'u', source: 'tdx_unusual', category: 'market', importance: 1, mine: true }), false)
})

test('readNewsNotify clamps values and keeps defaults for missing rows', () => {
  const cfg = readNewsNotify({ news: { notify: { thresholds: { macro: 9, industry: -2 }, perMinute: 50, mineBoost: false, quietStart: '22:00', quietEnd: '07:00' } } })
  assert.equal(cfg.thresholds.macro, 3)
  assert.equal(cfg.thresholds.industry, 0)
  assert.equal(cfg.thresholds.announcement, 2)
  assert.equal(cfg.perMinute, 10)
  assert.equal(cfg.mineBoost, false)
  assert.deepEqual(readNewsNotify(null), defaultNewsNotify)
  const merged = withNewsNotify({ news: { enabled: true, push: { enabled: true } }, other: 1 }, cfg)
  assert.equal(merged.other, 1)
  assert.equal(merged.news.enabled, true)
  assert.deepEqual(merged.news.push, { enabled: true })
  assert.equal(merged.news.notify.thresholds.macro, 3)
})

test('inQuietHours uses Beijing time and supports spanning midnight', () => {
  const at = (hm) => Date.parse(`2026-12-10T${hm}:00+08:00`)
  const cfg = { quietStart: '22:00', quietEnd: '08:00' }
  assert.equal(inQuietHours(cfg, at('23:30')), true)
  assert.equal(inQuietHours(cfg, at('07:59')), true)
  assert.equal(inQuietHours(cfg, at('08:00')), false)
  assert.equal(inQuietHours({ quietStart: '12:00', quietEnd: '13:00' }, at('12:30')), true)
  assert.equal(inQuietHours({ quietStart: '12:00', quietEnd: '' }, at('12:30')), false)
})

test('planNotify pops each cluster once, then only updates its source count', () => {
  const limiter = createLimiter()
  const now = 1_000_000
  assert.deepEqual(planNotify(limiter, { id: 'a:1', clusterId: 'c1', category: 'macro', importance: 2 }, now, 3), { action: 'pop', key: 'c1' })
  assert.deepEqual(planNotify(limiter, { id: 'b:1', clusterId: 'c1', category: 'macro', importance: 3 }, now + 1000, 3), { action: 'update', key: 'c1' })
})

test('planNotify limits one per category per minute and the global per-minute cap, merging the rest', () => {
  const limiter = createLimiter()
  const now = 2_000_000
  assert.equal(planNotify(limiter, { id: '1', category: 'macro', importance: 2 }, now, 3).action, 'pop')
  assert.equal(planNotify(limiter, { id: '2', category: 'macro', importance: 2 }, now + 10_000, 3).action, 'merge')
  assert.equal(planNotify(limiter, { id: '3', category: 'industry', importance: 3 }, now + 11_000, 3).action, 'pop')
  assert.equal(planNotify(limiter, { id: '4', category: 'overseas', importance: 3 }, now + 12_000, 3).action, 'pop')
  // 全局每分钟 3 条已满。
  assert.equal(planNotify(limiter, { id: '5', category: 'announcement', importance: 2 }, now + 13_000, 3).action, 'merge')
  // 与我相关按自己的“分类”限频，不和宏观抢名额。
  const mineLimiter = createLimiter()
  assert.equal(planNotify(mineLimiter, { id: '6', category: 'macro', importance: 2 }, now, 3).action, 'pop')
  assert.equal(planNotify(mineLimiter, { id: '7', category: 'macro', importance: 2, mine: true }, now + 1000, 3).action, 'pop')
  // 一分钟后名额恢复，同分类也能再弹。
  assert.equal(planNotify(limiter, { id: '8', category: 'macro', importance: 2 }, now + CATEGORY_GAP_MS + 13_001, 3).action, 'pop')
})

test('toast stickiness, targets and helpers', () => {
  assert.equal(toastSticky(3), true)
  assert.equal(toastSticky(2), false)
  assert.equal(notifyTarget({ id: 'cls:1', codes: ['600519'] }), '#/watch/stock/600519?news=cls%3A1')
  assert.equal(notifyTarget({ id: 'cls:2', codes: ['510300'] }), '#/watch/fund/510300?news=cls%3A2')
  assert.equal(notifyTarget({ id: 'cls:3', codes: [] }), '#/news/cls%3A3')
  assert.equal(securityNewsHref('000001'), '#/watch/stock/000001')
  assert.equal(clusterKey({ id: 'a', clusterId: '' }), 'a')
  assert.equal(clusterKey({ id: 'a', clusterId: 'c' }), 'c')
  assert.equal(sourceCount(['a', 'b', 'a']), 2)
  assert.equal(sourceCount([], 'x'), 1)
  assert.deepEqual(rememberSeen(['a', 'b', 'c'], 'a', 3), ['b', 'c', 'a'])
  assert.deepEqual(rememberSeen(['a', 'b', 'c'], 'd', 3), ['b', 'c', 'd'])
})

test('opening a notification folds the other sticky ones and drops the transient ones', async () => {
  const { foldAfterOpen } = await import('./notifyRules.ts')
  const toasts = [{ key: 'a', sticky: true }, { key: 'b', sticky: false }, { key: 'c', sticky: true }, { key: 'restore', sticky: true }]
  const folded = foldAfterOpen(toasts, 'c')
  assert.deepEqual(folded.toasts.map(t => t.key), ['a', 'restore'])
  assert.deepEqual([...folded.hidden].sort(), ['a', 'restore'])
})

test('a new notification only reveals itself, and is held back while the user is typing', async () => {
  const { revealOnPush } = await import('./notifyRules.ts')
  const hidden = new Set(['a', 'restore'])
  assert.deepEqual([...revealOnPush(hidden, { key: 'n', sticky: false }, false)].sort(), ['a', 'restore'])
  assert.deepEqual([...revealOnPush(hidden, { key: 'a', sticky: true }, false)], ['restore'])
  assert.equal(revealOnPush(hidden, { key: 'n', sticky: false }, true), null)
  assert.deepEqual([...revealOnPush(hidden, { key: 'u', sticky: true }, true)].sort(), ['a', 'restore', 'u'])
})

test('only one notification card is expanded at a time; single items win over digests', async () => {
  const { pickExpanded } = await import('./notifyRules.ts')
  const digest = { key: 'restore', sticky: true, kind: 'restore' }
  const older = { key: 'a', sticky: true, kind: 'item' }
  const newer = { key: 'b', sticky: false, kind: 'item' }
  const merged = { key: 'merged', sticky: false, kind: 'merged' }
  let r = pickExpanded([older, digest, newer, merged])
  assert.deepEqual(r.expanded.map(t => t.key), ['b'])
  assert.deepEqual(r.overflow.map(t => t.key), ['a', 'restore', 'merged'])
  r = pickExpanded([digest, merged])
  assert.deepEqual(r.expanded.map(t => t.key), ['merged'])
  r = pickExpanded([older])
  assert.deepEqual(r, { expanded: [older], overflow: [] })
  assert.equal(pickExpanded([older, newer, digest], 3).overflow.length, 0)
  // 带相关股票的单条资讯优先于更新的无股票资讯
  r = pickExpanded([older, newer], 1, (t) => t.key === 'a')
  assert.deepEqual(r.expanded.map(t => t.key), ['a'])
})
