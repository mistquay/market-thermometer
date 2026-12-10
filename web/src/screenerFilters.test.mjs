import assert from 'node:assert/strict'
import test from 'node:test'
import {
  SCREENER_DEFAULT_TOP_N, SCREENER_INIT, SCREENER_SESSION_KEY, clampTopN, cleanScreenerFilter, clearScreenerSession,
  isDefaultScreenerFilter, readScreenerSession, writeScreenerSession,
} from './screenerFilters.ts'

function memoryStorage() {
  const map = new Map()
  return {
    map,
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => { map.set(key, String(value)) },
    removeItem: (key) => { map.delete(key) },
  }
}

test('an empty or broken session falls back to the defaults', () => {
  const s = memoryStorage()
  assert.deepEqual(readScreenerSession(s), { filter: SCREENER_INIT, preset: '', topN: SCREENER_DEFAULT_TOP_N })
  s.setItem(SCREENER_SESSION_KEY, '{broken')
  assert.deepEqual(readScreenerSession(s), { filter: SCREENER_INIT, preset: '', topN: SCREENER_DEFAULT_TOP_N })
  const throwing = { getItem: () => { throw new Error('denied') }, setItem: () => { throw new Error('denied') }, removeItem: () => {} }
  assert.deepEqual(readScreenerSession(throwing).filter, SCREENER_INIT)
  assert.doesNotThrow(() => writeScreenerSession({ filter: SCREENER_INIT, preset: '', topN: 5 }, throwing))
})

test('filters, preset and TopN round-trip through the session', () => {
  const s = memoryStorage()
  const filter = { ...SCREENER_INIT, pePctMax: '20', industry: '880301', watched: true, sort: 'pe', desc: '0', factorWeights: { value: 40, quality: 30, dividend: 0, growth: 0, momentum: 30, lowVol: 0 } }
  writeScreenerSession({ filter, preset: 'low-pct', topN: 35 }, s)
  assert.deepEqual(readScreenerSession(s), { filter, preset: 'low-pct', topN: 35 })
  assert.equal(isDefaultScreenerFilter(filter), false)
  clearScreenerSession(s)
  assert.equal(s.map.size, 0)
})

test('unknown keys, wrong types and out-of-range enums are dropped', () => {
  const cleaned = cleanScreenerFilter({ kind: 'crypto', aboveMa200: 'yes', desc: 1, limit: 99999, peMax: 15, q: 'bank', evil: '<x>', watched: 'true',
    factorWeights: { value: 500, quality: 'x', momentum: -3, other: 9 } })
  assert.equal(cleaned.kind, 'stock')
  assert.equal(cleaned.aboveMa200, '')
  assert.equal(cleaned.desc, '1')
  assert.equal(cleaned.limit, 200)
  assert.equal(cleaned.peMax, '', 'numbers are not accepted where strings are expected')
  assert.equal(cleaned.q, 'bank')
  assert.equal(cleaned.watched, false)
  assert.equal('evil' in cleaned, false)
  assert.deepEqual(cleaned.factorWeights, { value: 100, quality: 0, dividend: 0, growth: 0, momentum: 0, lowVol: 0 })
  assert.equal(isDefaultScreenerFilter(cleanScreenerFilter(null)), true)
})

test('clampTopN keeps the 1–100 range of the TopN input', () => {
  assert.equal(clampTopN(0), SCREENER_DEFAULT_TOP_N)
  assert.equal(clampTopN('abc'), SCREENER_DEFAULT_TOP_N)
  assert.equal(clampTopN(7.9), 7)
  assert.equal(clampTopN(1000), 100)
})

test('conditions the multi-factor engine cannot apply are listed as plain labels', async () => {
  const { describeUnappliedScreenerConditions } = await import('./screenerFilters.ts')
  // 默认条件里只有“总市值 ≥ 50 亿”是真正的过滤
  assert.deepEqual(describeUnappliedScreenerConditions(SCREENER_INIT), ['总市值 ≥ 50 亿'])
  const filter = { ...SCREENER_INIT, mvMin: '', pePctMax: '20', peMin: '0', peMax: '25', industry: '880471', board: 'BK1', aboveMa200: '1', watched: true,
    ret20Min: '-5', ret20Max: '10', amtMin: '5000', sort: 'pe', factorWeights: { value: 50, quality: 50, dividend: 0, growth: 0, momentum: 0, lowVol: 0 } }
  assert.deepEqual(describeUnappliedScreenerConditions(filter, { 880471: '银行' }), [
    'PE(TTM) 0–25', '5年PE分位 ≤ 20%', '站上 MA200', '仅看自选', '前20日涨跌 -5–10%', '行业 银行', '板块 BK1',
  ])
  assert.deepEqual(describeUnappliedScreenerConditions({ ...SCREENER_INIT, mvMin: '', kind: 'fund', q: ' 红利 ' }), ['仅场内基金（多因子回测只覆盖 A 股）', '代码 / 名称含「红利」'])
})
