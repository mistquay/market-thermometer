import './test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'

// strategyLoop.ts 间接导入了无扩展名的 './fmt'，需要先注册解析钩子再动态导入。
const {
  LOOP_AI_CALLS, LOOP_REVIEW_PATH, loopConfirmMessage, loopNoteMarkdown, loopNoteTarget, loopNoteTitle, loopReviewBody, loopSteps, previewSpec, targetLabel,
} = await import('./strategyLoop.ts')

const base = {
  plugin: 'my-plugin', pluginSettings: { k: 1 },
  target: { kind: 'stock', code: '600519', name: '贵州茅台' },
  benchmark: '000300',
  buyLogic: 'or', buyRules: [{ type: 'thermo', op: 'lte', value: 30 }],
  sellLogic: 'or', sellRules: [{ type: 'thermo', op: 'gte', value: 75 }],
  positionPct: 1, buyStepPct: 0.3, cooldownDays: 5,
  stopLossPct: 0, takeProfitPct: 0, trailingPct: 12,
  from: '2014-01-01', split: '2021-01-01', costBps: 5, execLag: 1, initialCash: 500000,
}
const draft = {
  buyLogic: 'and', buyRules: [{ type: 'ma_cross', op: 'cross_up', param1: 20, param2: 60 }],
  sellLogic: 'or', sellRules: [{ type: 'rsi', op: 'gte', param1: 14, value: 70 }],
  stopLossPct: 8, takeProfitPct: 0, trailingPct: 0,
}
const metrics = (from, to, totalRet) => ({ period: '', from, to, days: 100, totalRet, cagr: totalRet / 2, maxDD: -0.18, sharpe: 0.91234, exposure: 0.5, trades: 12, winRate: 0.5, profitFactor: 1.4, benchRet: 0.1, benchCAGR: 0.05, benchMaxDD: -0.3 })
const result = {
  spec: { ...previewSpec(base, draft) }, from: '2014-01-02', to: '2026-12-08', days: 3000,
  dates: [], close: [], equity: [], benchEquity: [], position: [], marks: null, trades: null,
  summary: metrics('2014-01-02', '2026-12-08', 0.4567891234),
  inSample: metrics('2014-01-02', '2020-12-31', 0.6),
  outSample: metrics('2021-01-04', '2026-12-08', -0.05),
  yearly: [{ year: '2025', return: 0.1, benchmark: 0.05, excess: 0.05, maxDD: -0.08 }],
}

test('只有挑刺评审消耗 AI 配额，走现有的过拟合挑刺接口', () => {
  assert.equal(LOOP_AI_CALLS, 1)
  assert.equal(LOOP_REVIEW_PATH, '/api/ai/review/backtest')
})

test('草稿合并进编辑器设置：只覆盖规则与止损止盈，清掉插件，不改原对象', () => {
  const spec = previewSpec(base, draft)
  assert.deepEqual(spec.buyRules, draft.buyRules)
  assert.equal(spec.buyLogic, 'and')
  assert.deepEqual(spec.sellRules, draft.sellRules)
  assert.equal(spec.stopLossPct, 8)
  assert.equal(spec.trailingPct, 0)
  // 编辑器里的标的、区间、成本与仓位节奏保持不变
  assert.deepEqual(spec.target, base.target)
  assert.equal(spec.from, '2014-01-01')
  assert.equal(spec.split, '2021-01-01')
  assert.equal(spec.costBps, 5)
  assert.equal(spec.buyStepPct, 0.3)
  assert.equal(spec.initialCash, 500000)
  // 插件会让回测忽略草稿规则，必须清掉
  assert.equal('plugin' in spec, false)
  assert.equal('pluginSettings' in spec, false)
  // 深拷贝：修改结果不影响草稿和编辑器
  spec.buyRules[0].param1 = 5
  spec.target.code = '000001'
  assert.equal(draft.buyRules[0].param1, 20)
  assert.equal(base.target.code, '600519')
  assert.equal(base.plugin, 'my-plugin')
})

test('execLag 缺省按下一交易日成交，用户显式选的 0 保留', () => {
  const { execLag: _omit, ...noLag } = base
  assert.equal(previewSpec(noLag, draft).execLag, 1)
  assert.equal(previewSpec({ ...base, execLag: 0 }, draft).execLag, 0)
})

test('确认文案写明步骤、所用设置和预计 AI 调用次数', () => {
  const message = loopConfirmMessage(previewSpec(base, draft))
  assert.match(message, /预计 AI 调用 1 次/)
  assert.match(message, /贵州茅台 \(600519\)/)
  assert.match(message, /2014-01-01 至今/)
  assert.match(message, /样本外起始 2021-01-01/)
  assert.match(message, /下一交易日收盘成交/)
  assert.match(message, /不消耗 AI 配额/)
  assert.match(message, /不会保存策略，也不会下单/)
  assert.match(loopConfirmMessage({ ...previewSpec(base, draft), to: '2024-12-31', execLag: 0 }, 3), /2014-01-01 至 2024-12-31[\s\S]*信号日收盘成交[\s\S]*预计 AI 调用 3 次/)
})

test('标的名称：有名称时带代码，否则只显示代码', () => {
  assert.equal(targetLabel({ target: { kind: 'index', code: '000300', name: '沪深300' } }), '沪深300 (000300)')
  assert.equal(targetLabel({ target: { kind: 'crypto', code: 'BTC-USDT', name: '' } }), 'BTC-USDT')
})

test('挑刺请求体与回测页按钮口径一致：kind=custom、纯文本摘要、标量指标', () => {
  const body = loopReviewBody(result)
  assert.equal(body.kind, 'custom')
  assert.match(body.summary, /^AI 策略草稿回测预览\n贵州茅台 \(600519\)/)
  assert.match(body.summary, /样本外/)
  assert.ok(body.summary.length <= 3801)
  assert.equal(body.metrics.summary.totalRet, 0.456789)
  assert.equal(body.metrics.outSample.totalRet, -0.05)
  assert.deepEqual(body.warnings, [])
  assert.doesNotThrow(() => JSON.stringify(body))
})

test('步骤状态：回测没成功之前，AI 挑刺一律处于等待', () => {
  assert.deepEqual(loopSteps({ backtest: 'running', review: 'running' }).map((s) => s.status), ['done', 'running', 'pending'])
  assert.deepEqual(loopSteps({ backtest: 'error', review: 'error' }).map((s) => s.status), ['done', 'error', 'pending'])
  assert.deepEqual(loopSteps({ backtest: 'done', review: 'error' }).map((s) => s.status), ['done', 'done', 'error'])
  assert.deepEqual(loopSteps({ backtest: 'done', review: 'done' }).map((s) => s.key), ['draft', 'backtest', 'review'])
})

test('笔记归属：个股和 ETF 绑定标的，其余为通用', () => {
  assert.equal(loopNoteTarget({ target: { kind: 'stock', code: '600519', name: '' } }), 'stock:600519')
  assert.equal(loopNoteTarget({ target: { kind: 'fund', code: '510300', name: '' } }), 'fund:510300')
  assert.equal(loopNoteTarget({ target: { kind: 'index', code: '000300', name: '' } }), 'general')
  assert.equal(loopNoteTarget({ target: { kind: 'crypto', code: 'BTC-USDT', name: '' } }), 'general')
})

test('研究笔记包含草稿、回测摘要和 AI 挑刺结论', () => {
  assert.equal(loopNoteTitle(result), 'AI 策略闭环 · 贵州茅台 (600519) · 2026-12-08')
  const note = loopNoteMarkdown({ text: 'MA20 上穿 MA60 买入\nRSI 高于 70 卖出', draft, rules: ['买入 MA20 上穿 MA60', ''], result, review: '  样本外明显衰减。  ' })
  assert.match(note, /^## 策略草稿\n> MA20 上穿 MA60 买入 RSI 高于 70 卖出\n/)
  assert.match(note, /- 买入 MA20 上穿 MA60\n/)
  assert.doesNotMatch(note, /^- $/m)
  assert.match(note, /```json\n\{\n {2}"buyLogic": "and"/)
  assert.match(note, /## 回测预览\n贵州茅台 \(600519\) · 2014-01-02 ~ 2026-12-08（3000 个交易日） · 下一交易日收盘成交 · 单边成本 5 bp/)
  assert.match(note, /\| 全区间 \| 2014-01-02 ~ 2026-12-08 \| \+45\.68% \| \+22\.84% \| -18\.00% \| 0\.91 \| 12 \| \+10\.00% \|/)
  assert.match(note, /\| 样本外 \| 2021-01-04 ~ 2026-12-08 \| -5\.00% /)
  assert.match(note, /## AI 过拟合挑刺\n样本外明显衰减。\n/)
  assert.match(note, /不构成投资建议/)
  const bare = loopNoteMarkdown({ draft, result: { ...result, inSample: undefined, outSample: undefined }, review: '' })
  assert.doesNotMatch(bare, /样本内|样本外 \|/)
  assert.match(bare, /（无内容）/)
})
