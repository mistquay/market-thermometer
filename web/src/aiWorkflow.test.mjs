import test from 'node:test'
import assert from 'node:assert/strict'
import { buyCodes, compactMetrics, documentText, reasonKindLabel, screenLevel } from './aiWorkflow.ts'

test('排雷只取待买入的 6 位代码并去重', () => {
  const orders = [
    { code: '600519', side: 'buy' }, { code: 'sh600519', side: 'buy' }, { code: '000001', side: 'sell' },
    { code: '510300', side: 'buy' }, { code: 'abc', side: 'buy' }, null,
  ]
  assert.deepEqual(buyCodes(orders), ['600519', '510300'])
  assert.deepEqual(buyCodes(null), [])
  assert.equal(buyCodes(Array.from({ length: 80 }, (_, i) => ({ code: String(600000 + i), side: 'buy' }))).length, 50)
})

test('回测报告压成纯文本摘要并限长，指标只保留标量', () => {
  const doc = { title: '自定义策略回测报告', meta: ['600519', '2020 至 2026'], sections: [{ title: '样本表现', table: { columns: ['样本', '年化'], rows: [['样本内', '20%'], ['样本外', '3%']] } }, { title: '要点', bullets: ['换手高'] }] }
  const text = documentText(doc)
  assert.match(text, /自定义策略回测报告\n600519/)
  assert.match(text, /【样本表现】\n样本 \| 年化\n样本内 \| 20%\n样本外 \| 3%/)
  assert.match(text, /- 换手高/)
  assert.ok(documentText({ title: 'x'.repeat(5000), meta: [], sections: [] }).length <= 3801)
  assert.equal(documentText(null), '')
  assert.deepEqual(compactMetrics({ a: 0.1234567891, b: [1, 2], c: { d: Infinity, e: 'ok', f: { g: { h: 1 } } }, n: null }), { a: 0.123457, c: { e: 'ok', f: {} } })
})

test('风险等级与依据类型文案', () => {
  assert.equal(screenLevel('red').label, '高风险')
  assert.equal(screenLevel('unknown').label, '未见规则风险')
  assert.equal(reasonKindLabel('lockup'), '限售解禁')
  assert.equal(reasonKindLabel('x'), 'x')
})
