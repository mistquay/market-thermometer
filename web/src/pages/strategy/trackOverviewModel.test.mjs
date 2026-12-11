import test from 'node:test'
import assert from 'node:assert/strict'
import { excessCell, hitCell, maxDDCell, overviewHeadline, positionVerdictText, samplesCell, sortRows, TIER_META, zeroSignalReason } from './trackOverviewModel.ts'

const none = (note) => ({ samples: 0, sampleOf: '', hitRate: null, excess: null, excessOf: '', maxDD: null, maxDDOf: '', note, available: false })

const row = (patch = {}) => ({
  kind: 'position', subject: 'CN', label: '仓位建议', desc: '', group: 'market',
  backtest: {
    samples: 3100, sampleOf: '个交易日', hitRate: 0.54, excess: -0.0257, excessOf: '年化，对只看估值', maxDD: -0.2377, maxDDOf: '策略净值最大回撤',
    from: '2014-01-02', to: '2026-12-10', available: true,
  },
  live: { ...none('收盘后开始自动记录'), sampleOf: '次已到期' },
  liveCount: 0, sufficient: false, verdict: 'lags_baseline', tier: 'avoid', tierReason: '回测跑输基线',
  ...patch,
})

test('回测格子写数字和口径；跑输为负号并标 down', () => {
  const r = row()
  assert.deepEqual(samplesCell(r, 'backtest'), { text: '3,100 个交易日', sub: '2014–2026' })
  assert.equal(hitCell(r, 'backtest').text, '54%')
  const ex = excessCell(r, 'backtest')
  assert.equal(ex.text, '−2.6%')
  assert.equal(ex.tone, 'down')
  assert.equal(ex.sub, '年化，对只看估值')
  assert.equal(maxDDCell(r, 'backtest').text, '−23.8%')
})

test('上线样本不足时写“未开始 / 已累计 N 次 / 样本不足”，不出 0 或“—”', () => {
  const empty = row()
  assert.equal(samplesCell(empty, 'live').text, '未开始')
  assert.equal(hitCell(empty, 'live').text, '未开始')
  const some = row({ liveCount: 7, live: { ...none('样本不足'), sampleOf: '次已到期' } })
  assert.equal(samplesCell(some, 'live', 30).text, '已累计 7 次')
  assert.match(samplesCell(some, 'live', 30).sub, /满 30 次/)
  for (const cell of [hitCell(some, 'live'), excessCell(some, 'live'), maxDDCell(some, 'live')]) {
    assert.equal(cell.text, '样本不足')
  }
  for (const side of ['backtest', 'live']) {
    for (const fn of [samplesCell, hitCell, excessCell, maxDDCell]) {
      const text = fn(row({ backtest: none('核心指标历史还没同步完'), liveCount: 3 }), side).text
      assert.ok(!/^(0|0\.0%|—|-)$/.test(text), `${fn.name} ${side}: ${text}`)
    }
  }
})

test('无方向的信号命中率写“不适用”', () => {
  const r = row({ backtest: { ...row().backtest, hitRate: null } })
  assert.equal(hitCell(r, 'backtest').text, '不适用')
})

test('页首结论按分档计数；仓位建议跑输时直接点名', () => {
  const data = { horizon: 20, minSamples: 30, rows: [row(), row({ kind: 'timing', tier: 'watch' })], counts: { trust: 0, watch: 1, avoid: 1 } }
  assert.equal(overviewHeadline(data), '2 类信号里：1 类待观察、1 类不建议参考（看 20 个交易日后的表现）')
  assert.equal(positionVerdictText(data), '首页仓位建议的规则 2014–2026 回测年化跑输「只看估值」2.6 个百分点，不建议照着加减仓')
  const beat = { ...data, rows: [row({ backtest: { ...row().backtest, excess: 0.012, excessOf: '年化，对买入持有' } })] }
  assert.equal(positionVerdictText(beat), '首页仓位建议的规则 2014–2026 回测年化跑赢「买入持有」1.2 个百分点')
  assert.match(positionVerdictText({ ...data, rows: [row({ backtest: none('核心指标历史还没同步完') })] }), /还没同步完/)
  assert.equal(overviewHeadline({ ...data, rows: [] }), '还没有可统计的信号')
})

test('选股方案按分档、再按回测超额排序；大盘在前、个股事件在后', () => {
  const s = (subject, tier, excess) => row({ kind: 'screener', subject, group: 'screener', tier, backtest: { ...row().backtest, excess } })
  const rows = [row({ kind: 'news', group: 'event', tier: 'watch' }), s('a', 'avoid', -0.05), s('b', 'watch', 0.02), s('c', 'watch', 0.04), row()]
  assert.deepEqual(sortRows(rows).map((r) => r.subject === 'CN' ? r.kind : r.subject), ['position', 'c', 'b', 'a', 'news'])
  assert.equal(TIER_META.avoid.label, '不建议参考')
})

test('择时信号为 0 次时说明原因：缺数据的降级日不触发', () => {
  assert.match(zeroSignalReason(1234), /1,234 个交易日缺数据/)
  assert.match(zeroSignalReason(0), /每年只有 1–3 次/)
})

test('回测和上线都没有数据时整行一句话说明；有任一边数据时不合并', async () => {
  const { emptyRowText } = await import('./trackOverviewModel.ts')
  const empty = row({ backtest: none('回测在后台计算中'), live: none('收盘后开始自动记录'), liveCount: 0 })
  assert.equal(emptyRowText(empty), '回测：回测在后台计算中。上线：收盘后开始自动记录。')
  assert.equal(emptyRowText({ ...empty, liveCount: 4 }), '回测：回测在后台计算中。上线：已累计 4 次，样本不足。')
  // v4 P10：资讯 AI 方向判断样本不足时写“方向判断，尚无战绩”，不出 0
  const ai = { ...empty, kind: 'news_ai', backtest: { ...empty.backtest, note: '没有历史回放，战绩从上线开始累计' } }
  assert.equal(emptyRowText(ai), '方向判断，尚无战绩（收盘后开始自动记录）。')
  assert.equal(emptyRowText({ ...ai, liveCount: 1234 }), '方向判断，尚无战绩（已累计 1,234 次，样本不足）。')
  assert.equal(emptyRowText(row()), '')
})

test('“为什么这样分档”：先写这一行的证据，再写命中的规则（v4 P12）', async () => {
  const { tierExplain } = await import('./trackOverviewModel.ts')
  const [evidence, rule] = tierExplain(row())
  assert.equal(evidence, '回测超额 −2.6%（年化，对只看估值）；上线：还没有记录。')
  assert.match(rule, /回测跑输基线 → 不建议参考/)

  const watch = tierExplain(row({ tier: 'watch', liveCount: 6,
    backtest: { ...row().backtest, excess: 0.031, excessOf: '年化，对沪深300' } }), 30)
  assert.equal(watch[0], '回测超额 +3.1%（年化，对沪深300）；上线：已累计 6 次，满 30 次到期才算数。')
  assert.match(watch[1], /只有回测跑赢、上线不满 30 次时最多“待观察”/)

  const liveAvoid = tierExplain(row({ tier: 'avoid', backtest: none('没有历史回放，战绩从上线开始累计'), liveCount: 240, sufficient: true,
    live: { samples: 230, sampleOf: '次已到期', hitRate: 0.48, excess: -0.004, excessOf: '20 日平均超额', maxDD: null, maxDDOf: '', available: true } }))
  assert.equal(liveAvoid[0], '回测：没有历史回放，战绩从上线开始累计；上线：230 次已到期，20 日平均超额 −0.4%。')
  assert.match(liveAvoid[1], /上线满 30 次到期后平均跑输/)

  const trust = tierExplain(row({ tier: 'trust', backtest: { ...row().backtest, excess: 0.01 }, liveCount: 40, sufficient: true,
    live: { samples: 35, sampleOf: '次已到期', hitRate: 0.6, excess: 0.012, excessOf: '20 日平均超额', maxDD: null, maxDDOf: '', available: true } }))
  assert.match(trust[1], /上线满 30 次到期且平均跑赢、回测也跑赢 → 值得信/)

  const empty = tierExplain(row({ tier: 'watch', backtest: none('还没算过') }))
  assert.equal(empty[0], '回测：还没算过；上线：还没有记录。')
  assert.match(empty[1], /没有跑输的证据/)
})
