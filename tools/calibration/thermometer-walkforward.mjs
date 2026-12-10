#!/usr/bin/env node
// V14b 温度计走步校准：用被测实例的只读回测接口（POST /api/backtest，内存计算、不写库）跑走步检验，输出 Markdown 报告草稿。
//
// 用法（口令只放在当前进程环境变量里，不写文件、不打印）：
//   MT_BASE_URL=http://127.0.0.1:<经 SSH 隧道转发的端口> MT_PASSWORD=<口令> node tools/calibration/thermometer-walkforward.mjs > report.md
//
// 判定规则（跑之前定死，见 docs/thermometer-calibration.md）：
//   在同一组样本外测试窗上，比较“训练窗选参、测试窗验证”拼接出的分层持仓（估值底仓 + 温度计加减仓）年化
//   与“只看估值”基线年化（估值阈值不参与搜索，基线固定）。前者 ≥ 后者 → 保留分层规则并采用校准参数；
//   否则 → 按负责人决策 D1，把默认仓位规则换成“只看估值”。
//
// 做法：每组候选参数只跑一次全区间回测（打分与择时状态机都是点时计算，没有未来函数），再在客户端按窗口切净值。
// 选参目标与温度计实验室一致：训练窗夏普 − |最大回撤|。
//
// 市场广度：广度还没回填时，生效参数的四维等权会让每一天都成为“降级日”，状态机不武装、不触发，温度计等于没参与。
// 所以缺广度时显式把广度权重设为 0（不启用该维度，不算降级），保证检验的是“温度计三维”而不是“没有温度计”。
// 也可用 CAL_WEIGHTS=1,1,1,1 强制指定。

const BASE = (process.env.MT_BASE_URL || '').replace(/\/+$/, '')
const PASSWORD = process.env.MT_PASSWORD || ''
if (!BASE || !PASSWORD) {
  console.error('缺少 MT_BASE_URL 或 MT_PASSWORD')
  process.exit(2)
}

const FROM = process.env.CAL_FROM || '2014-01-01'
const COST_BPS = 5
const EXEC_LAG = 1
const TRAIN = Number(process.env.CAL_TRAIN || 36)
const TEST = Number(process.env.CAL_TEST || 12)
const RISK_FREE = 0.02

// 搜索网格：仓位底仓、加减仓步长、温度平滑。估值阈值固定为生效参数，保证“只看估值”基线在每个窗口都相同。
const GRID = {
  baseCheap: [0.8, 1],
  baseFair: [0.3, 0.5, 0.7],
  baseExpensive: [0, 0.2],
  step: [0, 0.1, 0.2, 0.3],
  emaSpan: [3, 5, 10],
}

let cookie = ''
async function call(method, path, body) {
  const res = await fetch(BASE + path, {
    method,
    headers: { 'Content-Type': 'application/json', ...(cookie ? { Cookie: cookie } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const setCookie = res.headers.get('set-cookie')
  if (setCookie) cookie = setCookie.split(',').map((part) => part.split(';')[0].trim()).filter((part) => part.includes('=')).join('; ')
  const text = await res.text()
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${text.slice(0, 200)}`)
  return text ? JSON.parse(text) : null
}

const pct = (x, d = 1) => (x == null || !Number.isFinite(x) ? '算不出' : `${x >= 0 ? '+' : '−'}${Math.abs(x * 100).toFixed(d)}%`)
const pts = (x) => `${x >= 0 ? '+' : '−'}${Math.abs(x * 100).toFixed(1)} 个百分点`

function addMonths(date, months) {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCMonth(d.getUTCMonth() + months)
  return d.toISOString().slice(0, 10)
}

/** 与温度计实验室相同的滚动窗：只保留测试窗完整的窗口。返回 [训练起, 训练止, 测试起, 测试止] 的日期下标。 */
function buildWindows(dates) {
  const first = dates[0]
  const last = dates.at(-1)
  const idx = (date) => dates.findIndex((d) => d >= date)
  const out = []
  for (let shift = 0; ; shift += TEST) {
    const trainFrom = addMonths(first, shift)
    const testFrom = addMonths(first, shift + TRAIN)
    const testEnd = addMonths(first, shift + TRAIN + TEST)
    if (testEnd > last) break
    const a = idx(trainFrom)
    const b = idx(testFrom)
    const c = idx(testEnd)
    if (a < 0 || b < 0 || c < 0 || b - a < 2 || c - b < 2) continue
    out.push({ train: [a, b - 1], test: [b, c - 1] })
  }
  return out
}

/** 窗口 [a, b] 的增长倍数、夏普（固定 2% 无风险利率）与最大回撤。起点用窗口前一天收盘，包含窗口第一天的涨跌。 */
function slice(equity, [a, b]) {
  const start = a > 0 ? a - 1 : a
  const rets = []
  let peak = equity[start]
  let dd = 0
  for (let i = start + 1; i <= b; i++) {
    rets.push(equity[i] / equity[i - 1] - 1)
    peak = Math.max(peak, equity[i])
    dd = Math.min(dd, equity[i] / peak - 1)
  }
  const mean = rets.reduce((s, x) => s + x, 0) / rets.length
  const sd = Math.sqrt(rets.reduce((s, x) => s + (x - mean) ** 2, 0) / Math.max(1, rets.length - 1))
  const sharpe = sd > 0 ? ((mean - RISK_FREE / 252) / sd) * Math.sqrt(252) : 0
  return { growth: equity[b] / equity[start], sharpe, maxDD: dd }
}

/** 把每个测试窗的净值片段首尾相接，返回拼接后的年化与最大回撤。 */
function stitch(dates, windows, pick) {
  let level = 1
  const path = [1]
  for (const [w, window] of windows.entries()) {
    const equity = pick(w)
    const [a, b] = window.test
    const start = a > 0 ? a - 1 : a
    for (let i = start + 1; i <= b; i++) {
      level *= equity[i] / equity[i - 1]
      path.push(level)
    }
  }
  const years = (Date.parse(dates[windows.at(-1).test[1]]) - Date.parse(dates[windows[0].test[0]])) / (365.25 * 86400000)
  let peak = 1
  let dd = 0
  for (const v of path) {
    peak = Math.max(peak, v)
    dd = Math.min(dd, v / peak - 1)
  }
  return { cagr: Math.pow(level, 1 / years) - 1, maxDD: dd }
}

function* candidates() {
  for (const baseCheap of GRID.baseCheap) for (const baseFair of GRID.baseFair) for (const baseExpensive of GRID.baseExpensive)
    for (const step of GRID.step) for (const emaSpan of GRID.emaSpan) yield { baseCheap, baseFair, baseExpensive, step, emaSpan }
}

async function main() {
  await call('POST', '/api/auth/login', { password: PASSWORD })
  const paramsResp = await call('GET', '/api/params')
  const active = paramsResp.sets.find((s) => s.active)
  const overview = await call('GET', '/api/overview')
  const breadth = (overview.inputs || []).find((input) => input.role === 'breadth')
  const weights = process.env.CAL_WEIGHTS
    ? process.env.CAL_WEIGHTS.split(',').map(Number)
    : breadth?.status === 'ok' ? active.params.weights : active.params.weights.map((w, i) => (i === 2 ? 0 : w))
  // 分层持仓（rule 为空）；其余沿用生效参数
  const base = { ...active.params, weights, position: { ...active.params.position, rule: '' } }

  const run = async (patch) => {
    const params = { ...base, emaSpan: patch.emaSpan, position: { ...base.position, ...patch, emaSpan: undefined } }
    delete params.position.emaSpan
    const res = await call('POST', '/api/backtest', { params, config: { from: FROM, costBps: COST_BPS, execLag: EXEC_LAG } })
    return res.result
  }

  const started = Date.now()
  const reference = await run({ emaSpan: base.emaSpan, ...active.params.position, rule: '' })
  const dates = reference.dates
  const by = (r, name) => r.strategies.find((s) => s.name === name)
  const windows = buildWindows(dates)
  const thermoSignals = reference.signals.filter((s) => s.source === 'thermometer').length
  const degradedDays = reference.events.filter((e) => e.type === 'DATA_DEGRADED').length

  const rows = []
  for (const cand of candidates()) {
    const r = await run(cand)
    const equity = by(r, 'layered').equity
    rows.push({ cand, equity, train: windows.map((w) => slice(equity, w.train)), test: windows.map((w) => slice(equity, w.test)), full: by(r, 'layered') })
  }
  const elapsed = (Date.now() - started) / 1000

  const select = (pool) => windows.map((_, w) => {
    let best = null
    for (const row of pool) {
      const t = row.train[w]
      const score = t.sharpe - Math.abs(t.maxDD)
      if (!best || score > best.score) best = { row, score }
    }
    return best.row
  })
  const chosen = select(rows)
  const chosenNoOverlay = select(rows.filter((row) => row.cand.step === 0))
  const wf = stitch(dates, windows, (w) => chosen[w].equity)
  const wfNoOverlay = stitch(dates, windows, (w) => chosenNoOverlay[w].equity)
  const valuation = stitch(dates, windows, () => by(reference, 'valuation').equity)
  const hold = stitch(dates, windows, () => by(reference, 'hold').equity)
  const current = stitch(dates, windows, () => by(reference, 'layered').equity)

  // 温度计加减仓的单独贡献：现行底仓，只改步长（同一样本外区间，不做选择）
  const overlay = []
  for (const step of GRID.step) {
    const row = rows.find((x) => x.cand.step === step && x.cand.emaSpan === base.emaSpan &&
      x.cand.baseCheap === active.params.position.baseCheap && x.cand.baseFair === active.params.position.baseFair && x.cand.baseExpensive === active.params.position.baseExpensive)
    if (row) overlay.push({ step, ...stitch(dates, windows, () => row.equity), full: row.full })
  }

  const decision = wf.cagr >= valuation.cagr ? 'keep' : 'switch'
  const out = []
  out.push(`<!-- 由 tools/calibration/thermometer-walkforward.mjs 生成：${new Date().toISOString()} -->`)
  out.push('')
  out.push('## 运行环境')
  out.push('')
  out.push(`- 生效参数：${active.name}（${active.version}）；仓位规则按分层持仓检验`)
  out.push(`- 市场广度输入：${breadth ? `${breadth.status}，${breadth.count} 天，最新 ${breadth.latest ?? '无'}` : '未配置'}；本次维度权重 ${weights.join(' / ')}`)
  out.push(`- 温度计在全区间（现行参数）发出正式信号 ${thermoSignals} 次，降级日 ${degradedDays} 天`)
  out.push(`- 区间：${dates[0]} ~ ${dates.at(-1)}；成本单边 ${COST_BPS}bp；下一交易日收盘成交`)
  out.push(`- 走步：训练 ${TRAIN} 个月、测试 ${TEST} 个月、步长 ${TEST} 个月，共 ${windows.length} 个测试窗（${dates[windows[0].test[0]]} ~ ${dates[windows.at(-1).test[1]]}）；网格 ${rows.length} 组；耗时 ${elapsed.toFixed(0)} 秒`)
  out.push(`- 网格：${Object.entries(GRID).map(([k, v]) => `${k} ${v.join('/')}`).join('；')}（估值阈值固定）`)
  out.push('')
  out.push('## 样本外结果（同一组测试窗）')
  out.push('')
  out.push('| 规则 | 样本外年化 | 样本外最大回撤 |')
  out.push('|---|---|---|')
  out.push(`| 分层持仓：每个测试窗用训练窗选出的参数（走步校准后） | ${pct(wf.cagr)} | ${pct(wf.maxDD)} |`)
  out.push(`| 同上，但只在步长 0（不用温度计）的参数里选 | ${pct(wfNoOverlay.cagr)} | ${pct(wfNoOverlay.maxDD)} |`)
  out.push(`| 分层持仓：现行参数不变 | ${pct(current.cagr)} | ${pct(current.maxDD)} |`)
  out.push(`| 只看估值（基线） | ${pct(valuation.cagr)} | ${pct(valuation.maxDD)} |`)
  out.push(`| 买入持有 | ${pct(hold.cagr)} | ${pct(hold.maxDD)} |`)
  out.push('')
  out.push(`走步校准后的分层持仓比只看估值 ${pts(wf.cagr - valuation.cagr)}；温度计加减仓带来的样本外差别 ${pts(wf.cagr - wfNoOverlay.cagr)}。`)
  out.push('')
  out.push('## 温度计加减仓的贡献（现行底仓与平滑，只改步长）')
  out.push('')
  out.push('| 加减仓步长 | 样本外年化 | 样本外最大回撤 | 全区间年化 |')
  out.push('|---|---|---|---|')
  for (const row of overlay) out.push(`| ${row.step} | ${pct(row.cagr)} | ${pct(row.maxDD)} | ${pct(row.full.cagr)} |`)
  out.push('')
  out.push('## 每个测试窗选出的参数')
  out.push('')
  out.push('| 测试窗 | 便宜 / 合理 / 昂贵底仓 | 步长 | 平滑 | 测试窗收益 | 只看估值 |')
  out.push('|---|---|---|---|---|---|')
  for (const [w, window] of windows.entries()) {
    const c = chosen[w].cand
    const v = slice(by(reference, 'valuation').equity, window.test)
    out.push(`| ${dates[window.test[0]]} ~ ${dates[window.test[1]]} | ${c.baseCheap} / ${c.baseFair} / ${c.baseExpensive} | ${c.step} | ${c.emaSpan} | ${pct(chosen[w].test[w].growth - 1)} | ${pct(v.growth - 1)} |`)
  }
  out.push('')
  out.push('## 全区间（与首页战绩条同口径）')
  out.push('')
  out.push(`${reference.from} ~ ${reference.to}：分层持仓（现行参数）年化 ${pct(by(reference, 'layered').cagr)}，只看估值 ${pct(by(reference, 'valuation').cagr)}，买入持有 ${pct(by(reference, 'hold').cagr)}。`)
  out.push('')
  out.push('## 判定')
  out.push('')
  out.push(decision === 'keep'
    ? '走步校准后的分层持仓样本外不低于只看估值：保留分层规则。'
    : '走步校准后的分层持仓样本外仍跑输只看估值：按决策 D1，默认仓位规则改为只看估值。')
  console.log(out.join('\n'))
}

main().catch((err) => {
  console.error(err.message)
  process.exit(1)
})
