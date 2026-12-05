import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { metricOptions, normalizeCondition, opsFor, describeCondition, isCloseMetric } from './compositeConditions.mjs'
import { newsQuery, safeExternalURL, newsCodeKind } from './newsLogic.mjs'

const read = name => readFile(new URL(`./${name}`, import.meta.url), 'utf8')

test('news_important 只对 A 股 / ETF 可选，比较符只有 ≥，阈值为 1/2/3 并带回看窗口', () => {
  const stock = { kind: 'stock', code: '600000', metric: 'price', op: 'gte', threshold: 0 }
  assert.ok(metricOptions(stock).some(([v]) => v === 'news_important'))
  assert.ok(!metricOptions({ ...stock, kind: 'crypto' }).some(([v]) => v === 'news_important'))
  assert.deepEqual(opsFor('news_important'), ['gte'])
  const n = normalizeCondition({ ...stock, metric: 'news_important', op: 'cross_up', threshold: 7 })
  assert.equal(n.op, 'gte')
  assert.equal(n.threshold, 1)
  assert.equal(n.windowHours, 24)
  assert.ok(isCloseMetric('news_important'))
  assert.match(describeCondition({ ...n, threshold: 2, windowHours: 12 }), /近 12 小时.*重要及以上/)
  const back = normalizeCondition({ ...n, metric: 'price' })
  assert.equal(back.windowHours, undefined)
  // 价格不允许上穿/下穿（后端拒绝），切换类别到加密时不适用的收盘指标会被替换
  assert.ok(!opsFor('price').includes('cross_up'))
  assert.equal(normalizeCondition({ ...stock, kind: 'crypto', metric: 'rsi14' }).metric, 'price')
})

test('新闻查询支持 codes 并只放行 6 位代码；外链只允许 http/https', () => {
  const q = new URLSearchParams(newsQuery({ codes: ['600000', 'abc', '600000', '510300'], minImportance: 1, limit: 20 }))
  assert.equal(q.get('codes'), '600000,510300')
  assert.equal(q.get('minImportance'), '1')
  assert.equal(safeExternalURL('javascript:alert(1)'), '')
  assert.equal(safeExternalURL(' https://a.example/x '), 'https://a.example/x')
  assert.equal(newsCodeKind('510300'), 'fund')
  assert.equal(newsCodeKind('600000'), 'stock')
})

test('持仓新闻卡片纯文本渲染并挂载到模拟盘与组合页', async () => {
  const card = await read('HoldingsNews.tsx')
  assert.doesNotMatch(card, /dangerouslySetInnerHTML/)
  assert.match(card, /safeExternalURL\(item\.url\)/)
  assert.match(card, /minImportance: 1/)
  assert.match(card, /#\/quote\?kind=/)
  assert.match(await read('Sim.tsx'), /<HoldingsNews codes=/)
  const portfolio = await read('Portfolio.tsx')
  assert.match(portfolio, /<HoldingsNews codes=\{current\.items\.filter\(\(it\) => it\.kind !== 'ofund'\)/)
  for (const name of ['newsStore.tsx', 'HoldingsNews.tsx', 'CompositeConditionRow.tsx', 'Screener.tsx']) {
    assert.doesNotMatch(await read(name), /dangerouslySetInnerHTML/, name)
  }
})

test('选股器提供行业 / 概念筛选与行业列，复合告警编辑器使用条件行组件', async () => {
  const screener = await read('Screener.tsx')
  assert.match(screener, /params\.industry = st\.industry/)
  assert.match(screener, /params\.board = st\.board/)
  assert.match(screener, /label: '行内PE分位'/)
  assert.match(screener, /data\?\.boardNote/)
  const alerts = await read('PriceAlerts.tsx')
  assert.match(alerts, /<CompositeConditionRow /)
  assert.match(alerts, /describeCondition/)
})
