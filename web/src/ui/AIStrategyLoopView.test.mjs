import '../test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import ReactDOMServer from 'react-dom/server'

// .tsx 需在钩子注册后动态导入（见 src/test/registerTsx.mjs）。
const { StrategyLoopView } = await import('./AIStrategyLoopView.tsx')
const { EmptyState, ErrorState } = await import('./StateViews.tsx')

const h = React.createElement
const html = (element) => ReactDOMServer.renderToStaticMarkup(element)

/** 在组件返回的元素树里找元素（不展开子组件），用于断言回调接线。 */
function findAll(node, predicate, out = []) {
  if (Array.isArray(node)) {
    for (const child of node) findAll(child, predicate, out)
  } else if (node && typeof node === 'object' && 'props' in node) {
    if (predicate(node)) out.push(node)
    findAll(node.props.children, predicate, out)
  }
  return out
}

const metrics = { period: '', from: '2014-01-02', to: '2026-12-08', days: 3000, totalRet: 0.4567, cagr: 0.031, maxDD: -0.18, sharpe: 0.91, exposure: 0.5, trades: 12, winRate: 0.5, profitFactor: 1.4, benchRet: 0.1, benchCAGR: 0.01, benchMaxDD: -0.3 }
const result = {
  spec: { target: { kind: 'stock', code: '600519', name: '贵州茅台' }, execLag: 1 },
  from: '2014-01-02', to: '2026-12-08', days: 3000, summary: metrics, outSample: { ...metrics, totalRet: -0.05 }, yearly: [],
}
const handlers = () => ({ onRetryBacktest() {}, onRetryReview() {}, onStopReview() {}, onSaveNote() {} })
const view = (props) => h(StrategyLoopView, { ...handlers(), ...props })
const stepStatus = (markup) => [...markup.matchAll(/data-step="(\w+)" data-status="(\w+)"/g)].map((m) => `${m[1]}:${m[2]}`)

test('回测进行中：草稿已完成、回测进行中、挑刺等待', () => {
  const markup = html(view({ backtest: { status: 'running' }, review: { status: 'pending' } }))
  assert.deepEqual(stepStatus(markup), ['draft:done', 'backtest:running', 'review:pending'])
  assert.match(markup, /role="status"/)
  assert.match(markup, /正在用当前设置回测草稿/)
  assert.doesNotMatch(markup, /AI 过拟合挑刺/)
})

test('回测失败：用 ErrorState 给出可重试的错误，且不发起挑刺', () => {
  const props = { ...handlers(), backtest: { status: 'error', error: new Error('本地没有 600519 的日线') }, review: { status: 'pending' } }
  const markup = html(h(StrategyLoopView, props))
  assert.deepEqual(stepStatus(markup), ['draft:done', 'backtest:error', 'review:pending'])
  assert.match(markup, /role="alert"/)
  assert.match(markup, /预览回测失败：<\/strong>本地没有 600519 的日线/)
  assert.match(markup, /重试回测/)
  const [error] = findAll(StrategyLoopView(props), (el) => el.type === ErrorState)
  assert.equal(error.props.onRetry, props.onRetryBacktest)
})

test('回测完成后展示关键指标，AI 流式输出经 SafeMarkdown 渲染并可停止', () => {
  const markup = html(view({ backtest: { status: 'done', result }, review: { status: 'running', content: '**样本外衰减** <script>alert(1)</script>' } }))
  assert.deepEqual(stepStatus(markup), ['draft:done', 'backtest:done', 'review:running'])
  assert.match(markup, /贵州茅台 \(600519\) · 2014-01-02 ~ 2026-12-08（3000 个交易日）· 下一交易日收盘成交/)
  assert.match(markup, /\+45\.67%/)
  assert.match(markup, /-18\.00%/)
  assert.match(markup, /<strong[^>]*>样本外衰减<\/strong>/)
  assert.doesNotMatch(markup, /<script>/)
  assert.match(markup, />停止<\/button>/)
  assert.doesNotMatch(markup, /存成研究笔记/)
})

test('挑刺失败：可单独重试挑刺，并提示会再计 1 次配额', () => {
  const props = { ...handlers(), backtest: { status: 'done', result }, review: { status: 'error', error: '今日 AI 对话次数已达上限' } }
  const markup = html(h(StrategyLoopView, props))
  assert.deepEqual(stepStatus(markup), ['draft:done', 'backtest:done', 'review:error'])
  assert.match(markup, /AI 挑刺失败：<\/strong>今日 AI 对话次数已达上限/)
  assert.match(markup, /重试挑刺（再计 1 次配额）/)
  const [error] = findAll(StrategyLoopView(props), (el) => el.type === ErrorState)
  assert.equal(error.props.onRetry, props.onRetryReview)
})

test('挑刺被停止也给出可重试的错误', () => {
  const props = { ...handlers(), backtest: { status: 'done', result }, review: { status: 'stopped', content: '半截' } }
  const markup = html(h(StrategyLoopView, props))
  assert.match(markup, /AI 挑刺已停止/)
  assert.match(markup, /半截/)
  const [error] = findAll(StrategyLoopView(props), (el) => el.type === ErrorState)
  assert.equal(error.props.onRetry, props.onRetryReview)
})

test('未配置模型：空状态引导去 AI 配置页，并可重试', () => {
  const props = { ...handlers(), backtest: { status: 'done', result }, review: { status: 'not-configured', message: '' } }
  const markup = html(h(StrategyLoopView, props))
  assert.match(markup, /尚未配置 AI 模型/)
  assert.match(markup, /href="#\/system\/settings\?tab=ai"/)
  const [empty] = findAll(StrategyLoopView(props), (el) => el.type === EmptyState)
  assert.equal(empty.props.secondary.onClick, props.onRetryReview)
})

test('挑刺完成后可一键存成研究笔记，保存后按钮禁用', () => {
  const props = { ...handlers(), backtest: { status: 'done', result }, review: { status: 'done', content: '结论' } }
  const markup = html(h(StrategyLoopView, props))
  assert.deepEqual(stepStatus(markup), ['draft:done', 'backtest:done', 'review:done'])
  assert.match(markup, /一键存成研究笔记<\/button>/)
  assert.doesNotMatch(markup, />停止<\/button>/)
  const [button] = findAll(StrategyLoopView(props), (el) => el.type === 'button' && el.props.onClick === props.onSaveNote)
  assert.equal(button.props.disabled, false)
  const saved = html(view({ backtest: { status: 'done', result }, review: { status: 'done', content: '结论' }, saved: true }))
  assert.match(saved, /<button[^>]*disabled=""[^>]*>.*已存入研究笔记<\/button>/)
})
