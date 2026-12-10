import test from 'node:test'
import assert from 'node:assert/strict'
import { metricOptions, normalizeCondition, opsFor, describeCondition, isCloseMetric } from './compositeConditions.ts'
import { newsQuery, safeExternalURL, newsCodeKind } from './newsLogic.ts'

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
