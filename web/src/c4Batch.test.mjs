import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { cleanWeights, defaultMultiFactorSpec, multiFactorHref, parsePrefill, prefillFromScreener, summaryTiles, totalWeight, MF_FACTORS } from './multiFactor.mjs'
import { requestTimeoutMs, LONG_TIMEOUT_MS } from './api/timeouts.mjs'

const read = name => readFile(new URL(`./${name}`, import.meta.url), 'utf8')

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

test('选股器带入多因子回测：权重与成交额下限经 URL 预填并严格解析', () => {
  const prefill = prefillFromScreener({ value: 40, quality: 30, dividend: 0, growth: 0, momentum: 30, lowVol: 0 }, '5000')
  assert.deepEqual(prefill, { weights: { value: 40, quality: 30, momentum: 30 }, minAvgAmount: 5000 })
  const href = multiFactorHref(prefill)
  assert.match(href, /^#\/backtest\?workbench=multifactor&mf=/)
  const raw = new URLSearchParams(href.split('?')[1]).get('mf')
  assert.deepEqual(parsePrefill(raw), prefill)
  assert.equal(parsePrefill('{bad'), undefined)
  assert.deepEqual(parsePrefill(JSON.stringify({ weights: { evil: 1 }, topN: 999, minAvgAmount: -1, maxPerIndustry: 2 })), { maxPerIndustry: 2 })
  assert.equal(multiFactorHref(), '#/backtest?workbench=multifactor')
  assert.deepEqual(prefillFromScreener(undefined, ''), {})
})

test('结果摘要卡片', () => {
  const tiles = summaryTiles({ cagr: 0.12, benchCAGR: 0.01, excessCAGR: 0.11, vol: 0.2, maxDD: -0.3, sharpe: 0.6, infoRatio: null, annualTurnover: 10.1, totalCost: 0.14 })
  assert.equal(tiles.length, 9)
  assert.deepEqual(tiles[0], ['年化收益', '12.00%'])
  assert.deepEqual(tiles[6], ['信息比率', '—'])
  assert.deepEqual(tiles[7], ['年化单边换手', '10.10 倍'])
})

test('多因子工作台独立懒加载并接入选股器、模拟盘与长超时', async () => {
  const backtest = await read('Backtest.tsx')
  assert.match(backtest, /const MultiFactorBacktest = lazy\(\(\) => import\('\.\/MultiFactorBacktest'\)\)/)
  assert.match(backtest, /<MultiFactorBacktest key=/)
  assert.doesNotMatch(backtest, /multiFactorBacktest\(/, 'Backtest.tsx must not inline the multi-factor workbench')
  const workbench = await read('MultiFactorBacktest.tsx')
  assert.match(workbench, /useChartTheme\(\)/)
  assert.match(workbench, /<EChart option=\{navOption\}/)
  assert.match(await read('backtestRoute.ts'), /tab === 'multifactor'/)
  assert.match(await read('Screener.tsx'), /带入多因子回测/)
  const sim = await read('Sim.tsx')
  assert.match(sim, /<SimMultiFactorPanel /)
  const panel = await read('SimMultiFactorPanel.tsx')
  assert.match(panel, /api\.simFromMultiFactor\(accountId, sid, proposal\.confirm\)/)
  assert.equal(requestTimeoutMs('/api/multifactor/backtest'), LONG_TIMEOUT_MS)
  assert.equal(requestTimeoutMs('/api/sim/accounts/1/from-multifactor'), LONG_TIMEOUT_MS)
})
