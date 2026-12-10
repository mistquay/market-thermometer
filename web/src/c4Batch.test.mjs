import test from 'node:test'
import assert from 'node:assert/strict'
import { carriedFromScreener, cleanWeights, defaultMultiFactorSpec, multiFactorHref, parsePrefill, parseScreenNotes, prefillFromScreener, summaryTiles, totalWeight, MF_FACTORS } from './multiFactor.ts'
import { requestTimeoutMs, LONG_TIMEOUT_MS } from './api/timeouts.ts'

test('多因子默认方案与权重清洗', () => {
  const spec = defaultMultiFactorSpec(new Date('2026-12-05T00:00:00Z'))
  assert.equal(spec.from, '2023-12-05')
  assert.equal(spec.rebalance, 'monthly')
  assert.equal(spec.topN, 10)
  assert.ok(spec.excludeST)
  assert.equal(totalWeight(spec.weights), 100)
  assert.deepEqual(cleanWeights({ value: 30, magic: 50, pb: -1, momentum: 200 }), { value: 30, momentum: 100 })
  assert.equal(MF_FACTORS.length, 7)
})

test('选股器带入多因子回测：权重、成交额下限与 TopN 经 URL 预填并严格解析', () => {
  const prefill = prefillFromScreener({ factorWeights: { value: 40, quality: 30, dividend: 0, growth: 0, momentum: 30, lowVol: 0 }, amtMin: '5000' }, 25)
  assert.deepEqual(prefill, { weights: { value: 40, quality: 30, momentum: 30 }, minAvgAmount: 5000, topN: 25 })
  const href = multiFactorHref(prefill)
  assert.match(href, /^#\/backtest\?workbench=multifactor&mf=/)
  const raw = new URLSearchParams(href.split('?')[1]).get('mf')
  assert.deepEqual(parsePrefill(raw), prefill)
  assert.equal(parsePrefill('{bad'), undefined)
  assert.deepEqual(parsePrefill(JSON.stringify({ weights: { evil: 1 }, topN: 999, minAvgAmount: -1, maxPerIndustry: 2 })), { maxPerIndustry: 2 })
  assert.equal(multiFactorHref(), '#/backtest?workbench=multifactor')
  assert.deepEqual(prefillFromScreener(undefined), {})
  assert.deepEqual(prefillFromScreener({ amtMin: '' }, 0), {})
})

test('选股器 TopN 夹到多因子引擎的 3–50 区间', () => {
  assert.equal(prefillFromScreener({}, 1).topN, 3)
  assert.equal(prefillFromScreener({}, 100).topN, 50)
  assert.equal(prefillFromScreener({}, 12.7).topN, 12)
})

test('未应用的选股条件以纯文本随链接带到回测页', () => {
  const notes = ['5年PE分位 ≤ 20%', '行业 银行']
  const href = multiFactorHref({ topN: 10 }, notes)
  const query = new URLSearchParams(href.split('?')[1])
  assert.deepEqual(parseScreenNotes(query.get('screen')), notes)
  assert.equal(new URLSearchParams(multiFactorHref({ topN: 10 }, []).split('?')[1]).get('screen'), null)
  assert.equal(parseScreenNotes('{bad'), undefined)
  assert.equal(parseScreenNotes(JSON.stringify({ a: 1 })), undefined)
  assert.deepEqual(parseScreenNotes(JSON.stringify([1, ' ok ', '', 'x'.repeat(200)])), ['ok', 'x'.repeat(80)])
  assert.equal(parseScreenNotes(JSON.stringify(Array.from({ length: 40 }, (_, i) => `c${i}`))).length, 24)
})

test('结果摘要卡片', () => {
  const tiles = summaryTiles({ cagr: 0.12, benchCAGR: 0.01, excessCAGR: 0.11, vol: 0.2, maxDD: -0.3, sharpe: 0.6, infoRatio: null, annualTurnover: 10.1, totalCost: 0.14 })
  assert.equal(tiles.length, 9)
  assert.deepEqual(tiles[0], ['年化收益', '12.00%'])
  assert.deepEqual(tiles[6], ['信息比率', '—'])
  assert.deepEqual(tiles[7], ['年化单边换手', '10.10 倍'])
})

test('多因子回测与模拟盘多因子建仓走长超时', () => {
  assert.equal(requestTimeoutMs('/api/multifactor/backtest'), LONG_TIMEOUT_MS)
  assert.equal(requestTimeoutMs('/api/sim/accounts/1/from-multifactor'), LONG_TIMEOUT_MS)
})

test('回测页只说明实际带入的参数', () => {
  assert.deepEqual(carriedFromScreener(undefined), [])
  assert.deepEqual(carriedFromScreener({ topN: 20 }), ['持股数量 20'])
  assert.deepEqual(carriedFromScreener({ weights: { value: 1 }, minAvgAmount: 3000, topN: 8 }), ['综合打分权重', '成交额下限', '持股数量 8'])
})
