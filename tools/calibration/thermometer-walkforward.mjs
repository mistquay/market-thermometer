#!/usr/bin/env node
// V14b 温度计走步校准：用被测实例已有的只读接口（温度计实验室 + 回测）跑一次走步检验，输出 Markdown 报告草稿。
// 不写库、不改生效参数；温度计实验室同一时间只允许一个任务。
//
// 用法（口令只放在当前进程环境变量里，不写文件、不打印）：
//   MT_BASE_URL=http://127.0.0.1:<经 SSH 隧道转发的端口> MT_PASSWORD=<口令> node tools/calibration/thermometer-walkforward.mjs > report.md
//
// 判定规则（跑之前定死，见 docs/thermometer-calibration.md）：
//   在同一组样本外测试窗上，比较“训练窗选参、测试窗验证”拼接出的分层持仓（估值底仓 + 温度计加减仓）年化
//   与“只看估值”基线年化（阈值不参与搜索，基线固定）。前者 ≥ 后者 → 保留分层规则并采用校准参数；
//   否则 → 按负责人决策 D1，把默认仓位规则换成“只看估值”。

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

// 搜索网格：仓位底仓、加减仓步长、温度平滑。估值阈值固定为生效参数，保证“只看估值”基线在每个窗口都相同。
const GRID = {
  baseCheap: [0.8, 1],
  baseFair: [0.3, 0.5, 0.7],
  baseExpensive: [0, 0.2],
  step: [0, 0.1, 0.2, 0.3],
  emaSpan: [3, 5, 10],
}
// 温度计加减仓的贡献：同一底仓（生效参数），步长 0 与 > 0 在同一样本外区间直接比较，不做选择。
const STEPS = [0, 0.1, 0.2, 0.3]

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

function cagr(equity, dates) {
  if (!equity.length || !dates.length) return null
  const years = (Date.parse(dates.at(-1)) - Date.parse(dates[0])) / (365.25 * 86400000)
  if (years <= 0) return null
  return Math.pow(equity.at(-1) / equity[0], 1 / years) - 1
}

function maxDD(equity) {
  let peak = -Infinity
  let worst = 0
  for (const v of equity) {
    peak = Math.max(peak, v)
    worst = Math.min(worst, v / peak - 1)
  }
  return worst
}

const pct = (x, d = 1) => (x == null || !Number.isFinite(x) ? '算不出' : `${x >= 0 ? '+' : '−'}${Math.abs(x * 100).toFixed(d)}%`)
const pts = (x) => `${x >= 0 ? '+' : '−'}${Math.abs(x * 100).toFixed(1)} 个百分点`

async function backtest(params, from, to) {
  const res = await call('POST', '/api/backtest', { params, config: { from, to, costBps: COST_BPS, execLag: EXEC_LAG } })
  const by = Object.fromEntries(res.result.strategies.map((s) => [s.name, s]))
  return { res, by }
}

async function main() {
  await call('POST', '/api/auth/login', { password: PASSWORD })
  const paramsResp = await call('GET', '/api/params')
  const active = paramsResp.sets.find((s) => s.active)
  const overview = await call('GET', '/api/overview')
  const breadth = (overview.inputs || []).find((input) => input.role === 'breadth')

  const started = Date.now()
  const lab = await call('POST', '/api/backtest/temperature-lab', {
    from: FROM, trainMonths: TRAIN, testMonths: TEST, stepMonths: TEST, costBps: COST_BPS, execLag: EXEC_LAG, grid: GRID,
  })
  const labSec = (Date.now() - started) / 1000
  const curve = lab.oosCurve
  const oosFrom = curve.dates[0]
  const oosTo = curve.dates.at(-1)
  const oosCagr = cagr(curve.equity, curve.dates)
  const oosDD = maxDD(curve.equity)

  // 同一样本外区间上的固定规则：只看估值、买入持有、现行分层参数。
  const fixed = await backtest(active.params, oosFrom, oosTo)
  const val = fixed.by.valuation
  const hold = fixed.by.hold
  const layered = fixed.by.layered
  // 全区间（与首页战绩条同口径）。
  const full = await backtest(active.params, FROM, '')

  const overlay = []
  for (const step of STEPS) {
    const { by } = await backtest({ ...active.params, position: { ...active.params.position, step } }, oosFrom, oosTo)
    overlay.push({ step, cagr: by.layered.cagr, maxDD: by.layered.maxDD })
  }

  const decision = oosCagr != null && oosCagr >= val.cagr ? 'keep' : 'switch'
  const top = lab.candidates.slice(0, 5)
  const out = []
  out.push(`<!-- 由 tools/calibration/thermometer-walkforward.mjs 生成：${new Date().toISOString()} -->`)
  out.push('')
  out.push('## 运行环境')
  out.push('')
  out.push(`- 生效参数：${active.name}（${active.version}）`)
  out.push(`- 市场广度输入：${breadth ? `${breadth.status}，${breadth.count} 天，最新 ${breadth.latest ?? '无'}` : '未配置'}`)
  out.push(`- 区间：${FROM} 起；成本单边 ${COST_BPS}bp；下一交易日收盘成交`)
  out.push(`- 走步：训练 ${TRAIN} 个月、测试 ${TEST} 个月、步长 ${TEST} 个月，共 ${lab.windows} 个测试窗；网格 ${lab.count} 组；耗时 ${labSec.toFixed(0)} 秒`)
  out.push(`- 网格：${Object.entries(GRID).map(([k, v]) => `${k} ${v.join('/')}`).join('；')}（估值阈值固定）`)
  out.push('')
  out.push('## 样本外结果（同一组测试窗）')
  out.push('')
  out.push('| 规则 | 样本外年化 | 样本外最大回撤 |')
  out.push('|---|---|---|')
  out.push(`| 分层持仓：每个测试窗用训练窗选出的参数（走步校准后） | ${pct(oosCagr)} | ${pct(oosDD)} |`)
  out.push(`| 分层持仓：现行参数不变 | ${pct(layered.cagr)} | ${pct(layered.maxDD)} |`)
  out.push(`| 只看估值（基线） | ${pct(val.cagr)} | ${pct(val.maxDD)} |`)
  out.push(`| 买入持有 | ${pct(hold.cagr)} | ${pct(hold.maxDD)} |`)
  out.push('')
  out.push(`样本外区间 ${oosFrom} ~ ${oosTo}。走步校准后的分层持仓比只看估值 ${pts(oosCagr - val.cagr)}。`)
  out.push('')
  out.push('## 温度计加减仓的贡献（现行底仓，只改步长，样本外区间）')
  out.push('')
  out.push('| 加减仓步长 | 年化 | 最大回撤 |')
  out.push('|---|---|---|')
  for (const row of overlay) out.push(`| ${row.step} | ${pct(row.cagr)} | ${pct(row.maxDD)} |`)
  out.push('')
  out.push('## 每个测试窗选出的参数')
  out.push('')
  out.push(`实验室网格前 5 名（按样本外夏普 − |回撤| − 稳定性惩罚排序，仅供参考）：`)
  out.push('')
  out.push('| 便宜底仓 | 合理底仓 | 昂贵底仓 | 步长 | 平滑 | 平均样本外收益 / 窗 | 平均样本外回撤 / 窗 |')
  out.push('|---|---|---|---|---|---|---|')
  for (const c of top) {
    const p = c.params.position
    out.push(`| ${p.baseCheap} | ${p.baseFair} | ${p.baseExpensive} | ${p.step} | ${c.params.emaSpan} | ${pct(c.outReturn)} | ${pct(c.outDrawdown)} |`)
  }
  out.push('')
  out.push('## 全区间（与首页战绩条同口径）')
  out.push('')
  out.push(`${full.res.result.from} ~ ${full.res.result.to}：分层持仓年化 ${pct(full.by.layered.cagr)}，只看估值 ${pct(full.by.valuation.cagr)}，买入持有 ${pct(full.by.hold.cagr)}。`)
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
