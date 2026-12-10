import '../test/registerTsx.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import ReactDOMServer from 'react-dom/server'
import { backtestText, liveDays, liveText, trackRecordView } from './trackRecordModel.ts'

const { TrackRecordChipView } = await import('./TrackRecordChip.tsx')

const NOW = new Date('2026-12-10T10:00:00+08:00')

const position = (patch = {}) => ({
  kind: 'position',
  subject: 'CN',
  horizon: 20,
  backtest: {
    kind: 'position', from: '2014-01-02', to: '2026-12-09', excess: -0.025,
    strategy: { name: 'layered', label: '估值底仓 + 温度加减仓', cagr: 0.036, totalRet: 0.579, maxDD: -0.238 },
    baseline: { name: 'valuation', label: '只看估值', cagr: 0.061, totalRet: 1.17, maxDD: -0.3 },
    hold: { name: 'hold', label: '买入持有', cagr: 0.045, totalRet: 0.72, maxDD: -0.45 },
  },
  live: { count: 5, n: 0, since: '2026-12-04', horizon: 20, hitRate: null, avgRet: null, avgExcess: null, maxDD: null },
  sufficient: false,
  verdict: 'lags_baseline',
  minSamples: 30,
  ...patch,
})

test('仓位建议跑输估值基线：直接写出差距，并用 warn 色', () => {
  const v = trackRecordView(position(), NOW)
  assert.equal(v.tone, 'warn')
  assert.equal(v.backtest, '回测 2014–2026 年化 +3.6% · 跑输估值基线 2.5 个百分点')
  assert.equal(v.live, '上线 7 天 · 样本不足（已累计 5 次）')
  assert.match(v.title, /只看估值：年化 \+6\.1%/)
})

test('跑赢基线、上线样本充足时给出比率', () => {
  const data = position({
    verdict: 'beats_baseline', sufficient: true,
    backtest: { ...position().backtest, excess: 0.012 },
    live: { count: 40, n: 32, since: '2026-06-01', horizon: 20, hitRate: 0.5625, avgRet: 0.01, avgExcess: -0.004, maxDD: -0.03 },
  })
  const v = trackRecordView(data, NOW)
  assert.equal(v.tone, 'ok')
  assert.match(v.backtest, /跑赢估值基线 1\.2 个百分点/)
  assert.equal(v.live, '上线 193 天 · 32 次 · 20 日平均超额 −0.4% · 命中 56%')
})

test('没有回测与没有上线记录时说清原因，不出现 0 或“—”', () => {
  const data = position({ backtest: null, reason: '核心指标历史还没同步完，暂时没有回测', verdict: 'insufficient', live: { count: 0, n: 0, horizon: 20, hitRate: null, avgRet: null, avgExcess: null, maxDD: null } })
  assert.equal(backtestText(data), '回测：核心指标历史还没同步完，暂时没有回测')
  assert.equal(liveText(data, NOW), '上线跟踪：收盘后开始自动记录')
  assert.equal(trackRecordView(data, NOW).tone, 'muted')
  assert.equal(backtestText({ ...data, reason: undefined }), '回测：无历史回放')
})

test('择时与选股方案的回测文案', () => {
  const timing = position({ kind: 'timing', backtest: { kind: 'timing', from: '2014-01-02', to: '2026-12-09', excess: -0.004, signals: 18, hitRate: 0.61, horizon: 20 } })
  assert.equal(backtestText(timing), '回测 2014–2026 共 18 次信号 · 20 日方向命中 61% · 比任意一天买入少 0.4 个百分点')
  const screener = position({ kind: 'screener', backtest: { kind: 'screener', from: '2023-12-01', to: '2026-12-09', excess: 0.031, strategy: { name: 'garp', label: 'GARP', cagr: 0.08, totalRet: 0.3, maxDD: -0.2 } } })
  assert.equal(backtestText(screener), '回测 2023–2026 年化 +8.0% · 跑赢沪深300 3.1 个百分点')
})

test('liveDays：含当天、非法日期返回 null', () => {
  assert.equal(liveDays('2026-12-10', NOW), 1)
  assert.equal(liveDays('2026-12-04', NOW), 7)
  assert.equal(liveDays('bad', NOW), null)
  assert.equal(liveDays(undefined, NOW), null)
})

test('TrackRecordChipView 带 data-ux-block 标记与 verdict', () => {
  const html = ReactDOMServer.renderToStaticMarkup(React.createElement(TrackRecordChipView, { data: position(), now: NOW }))
  assert.match(html, /data-ux-block="track-record"/)
  assert.match(html, /data-verdict="lags_baseline"/)
  assert.match(html, /border-\[var\(--warn\)\]/)
  assert.match(html, /跑输估值基线 2\.5 个百分点/)
})

test('V14b：默认规则改为只看估值后，仓位战绩对照买入持有，首页说明规则', async () => {
  const { positionRuleNote } = await import('./trackRecordModel.ts')
  const data = position({
    verdict: 'beats_baseline',
    backtest: {
      kind: 'position', from: '2014-01-02', to: '2026-12-10', excess: 0.019,
      strategy: { name: 'valuation', label: '只看估值', cagr: 0.062, totalRet: 1.18, maxDD: -0.297 },
      baseline: { name: 'hold', label: '买入持有', cagr: 0.043, totalRet: 0.73, maxDD: -0.467 },
    },
  })
  assert.equal(backtestText(data), '回测 2014–2026 年化 +6.2% · 跑赢买入持有 1.9 个百分点')
  assert.match(positionRuleNote('valuation'), /只看估值/)
  assert.equal(positionRuleNote(''), '')
  assert.equal(positionRuleNote(undefined), '')
})
