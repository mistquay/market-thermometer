// V0 产品体验评审：把 results.json 渲染成报告草稿（Markdown）。
// 草稿只包含脚本观测到的事实与自动检查结果；分数与问题清单由评审者看截图后填写（README 第 3、4 节）。
// 报告里不出现被评审实例的地址、端口或任何口令。
import { autoFindingSeverity } from './checks.mjs'

const PHASE_LABEL = { pre: '盘前', intraday: '盘中', midday: '午休', post: '盘后', closed: '休市', any: '任意' }

export function renderReport(run) {
  const lines = []
  const push = (...xs) => lines.push(...xs)
  push(`# 体验评审报告草稿（${run.startedAtShanghai} 北京时间）`, '')
  push(`- 时段：${PHASE_LABEL[run.marketPhase] ?? run.marketPhase}；视口 ${run.viewport}；主题 ${run.themes.join('、')}；${run.fresh ? '空库新部署实例' : '常规实例'}；${run.allowWrite ? '允许写入' : '只读'}`)
  push('- 分数与问题清单由评审者填写；下面只有脚本观测到的事实。', '')

  const c = run.completeness
  if (c) {
    push('## 数据完整度（评审前置条件，README 第 2 节）', '')
    push('| 数据域 | 状态 | 最新日期 | 覆盖 |', '|---|---|---|---|')
    for (const d of c.domains ?? []) push(`| ${d.name} | ${d.status} | ${d.latest || '—'} | ${d.covered}/${d.total} |`)
    const core = c.coreMetrics ?? []
    if (core.length) {
      const ok = core.filter((m) => m.behind === 0).length
      push('', `核心与日线指标：${ok}/${core.length} 项最新；缺失或落后：${core.filter((m) => m.behind !== 0).map((m) => m.name).join('、') || '无'}`)
    }
    if (c.stocks) push(`个股 ${c.stocks.stocks} 只（有日线 ${c.stocks.withBars} 只），场内基金 ${c.stocks.funds} 只`)
    if (c.overview) push(`打分：${c.overview.date}，温度 ${c.overview.tS ?? '空'}，估值档 ${c.overview.tier || '空'}，仓位 ${c.overview.position ?? '空'}`)
    push(`自选：${c.watchCount ?? '未知'} 只`, '')
  }

  push('## 汇总', '')
  push('| 场景 | 主题 | 点击 | 首屏四块 | 裸代码 | 0 墙 | 原始错误串 | 截图数 | 分数 |', '|---|---|---|---|---|---|---|---|---|')
  for (const r of run.results) {
    const sum = (key) => r.checks.reduce((n, ch) => n + ch[key].length, 0)
    const first = r.firstScreen ? (r.firstScreen.pass ? '通过' : `缺 ${r.firstScreen.missing.join('、')}`) : '—'
    push(`| ${r.id} | ${r.theme} | ${r.clicks} | ${first} | ${sum('bareCodes')} | ${sum('zeroWalls')} | ${sum('rawErrors')} | ${r.shots.length} | 待评 |`)
  }
  push('')

  for (const r of run.results) {
    push(`## ${r.id} ${r.title}（${r.theme}）`, '')
    push(`- 时段：${PHASE_LABEL[r.phase] ?? r.phase}；通过标准：${r.pass}`)
    push(`- 用时 ${r.seconds} 秒，点击 ${r.clicks} 次${r.error ? `；脚本出错：${r.error}` : ''}`, '')
    push('步骤与观测：', '')
    for (const s of r.steps) push(`- ${s.text}`)
    const findings = []
    if (r.firstScreen && !r.firstScreen.pass) findings.push(`[${autoFindingSeverity('firstScreen')}] 首屏缺 ${r.firstScreen.missing.join('、')}`)
    for (const ch of r.checks) {
      for (const b of ch.bareCodes) findings.push(`[${autoFindingSeverity('bareCode')}] 裸代码 ${b.code} @ ${b.where}（${ch.label}）：${b.sample}`)
      for (const p of ch.pendingNames) findings.push(`[${autoFindingSeverity('pendingName')}] 名称同步中 ${p.code} @ ${p.where}（${ch.label}）`)
      for (const z of ch.zeroWalls) findings.push(`[${autoFindingSeverity('zeroWall')}] 0 墙 @ 表格「${z.where}」（${ch.label}）：${z.zeroCells}/${z.numericCells} 个数值单元格为 0 或“—”`)
      for (const z of ch.zeroRows ?? []) findings.push(`[${autoFindingSeverity('zeroRow')}] 整行为 0 @ 表格「${z.where}」（${ch.label}）：${z.zeroRows} 行`)
      for (const e of ch.rawErrors) findings.push(`[${autoFindingSeverity('rawError')}] 原始错误串「${e.key}」（${ch.label}）：…${e.snippet}…`)
    }
    if (findings.length) {
      push('', '自动检查发现：', '')
      const shown = findings.slice(0, 30)
      for (const f of shown) push(`- ${f}`)
      if (findings.length > shown.length) push(`- 另有 ${findings.length - shown.length} 条，见 results.json`)
    }
    push('', `截图：${r.shots.map((s) => `\`${s}\``).join('、') || '无'}`, '')
  }
  return `${lines.join('\n')}\n`
}
