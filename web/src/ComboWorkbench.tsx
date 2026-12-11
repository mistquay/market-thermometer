import { fmtNumber, signedPct } from './fmt'
import { useEffect, useState, type FormEvent } from 'react'
import { Play, Plus, X } from 'lucide-react'
import { api, type ComboMetrics, type ComboResult, type ComboRun, type CustomStrategyItem, type Sufficiency } from './api'
import { BacktestSufficiencyNotice } from './BacktestSufficiencyNotice'
import { backtestConclusion } from './backtestConclusion'
import { BacktestConclusion } from './ui/BacktestConclusion'
import { isInsufficient } from './ui/stateViewsModel'
import EChart, { cssVar } from './EChart'
import { useTheme } from './theme'
import ResearchReportActions from './ResearchReport'
import { comboReport } from './researchReports'
import { ErrorState } from './ui/StateViews'

const thermo = [
  ['layered', '估值底仓＋温度计加减仓'], ['thermometer', '温度计信号持仓'], ['valuation', '估值档持仓'],
  ['ma200', '200 日均线择时'], ['hold', '沪深300 买入持有'],
] as const
const rebalanceModes: [ComboRun['rebalance'], string][] = [
  ['fixed_monthly', '固定权重 · 每月'], ['fixed_quarterly', '固定权重 · 每季'],
  ['inverse_vol_monthly', '逆波动率 · 每月'], ['inverse_vol_quarterly', '逆波动率 · 每季'],
]
const metricNumber = (value: number | null) => value == null ? '—' : fmtNumber(value,2)

export default function ComboWorkbench() {
  const [saved, setSaved] = useState<CustomStrategyItem[]>([])
  const [rows, setRows] = useState([{ key: 'temp:layered', weight: 50 }, { key: 'temp:ma200', weight: 50 }])
  const [period, setPeriod] = useState<ComboRun['period']>({ from: '', to: '', split: '2021-01-01', costBps: 0 })
  const [rebalance, setRebalance] = useState<ComboRun['rebalance']>('fixed_monthly')
  const [result, setResult] = useState<Sufficiency & ComboResult>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    api.customStrategies().then(({ items }) => { if (active) setSaved(items) }, (err: Error) => { if (active) setError(err.message) })
    return () => { active = false }
  }, [])

  const run = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      setResult(await api.comboBacktest({
        members: rows.map(row => row.key.startsWith('temp:') ? { thermo: row.key.slice(5) } : { strategyId: Number(row.key.slice(6)) }),
        weights: rows.map(row => row.weight), period, rebalance,
      }))
    } catch (err) { setError((err as Error).message) }
    finally { setBusy(false) }
  }

  return <div className="space-y-4">
    <form className="panel space-y-3 p-4" onSubmit={run}>
      <div className="flex flex-wrap items-center justify-between gap-2"><strong>母组合配置</strong><button type="submit" className="btn btn-primary" disabled={busy || rows.some(row => !row.key || !Number.isFinite(row.weight))}><Play size={15} />{busy ? '正在回测…' : '运行母组合'}</button></div>
      <fieldset disabled={busy} className="space-y-2">
        {rows.map((row, i) => <div className="grid items-end gap-2 grid-cols-[minmax(0,1fr)_minmax(5rem,8rem)_auto]" key={i}>
          <label className="field min-w-0"><span>子策略 {i + 1}</span><select required value={row.key} onChange={e => setRows(rows.map((item, index) => index === i ? { ...item, key: e.target.value } : item))}>
            <option value="">选择子策略</option>
            <optgroup label="大盘温度策略">{thermo.map(([key, label]) => <option key={key} value={`temp:${key}`} disabled={rows.some((r, j) => j !== i && r.key === `temp:${key}`)}>{label}</option>)}</optgroup>
            {saved.length > 0 && <optgroup label="已保存策略">{saved.map(item => <option key={item.id} value={`saved:${item.id}`} disabled={rows.some((r, j) => j !== i && r.key === `saved:${item.id}`)}>{item.name} · {item.spec.rotation ? '轮动' : '自定义'}</option>)}</optgroup>}
          </select></label>
          <label className="field"><span>初始权重</span><input aria-label={`初始权重 ${i + 1}`} type="number" min="0" step="any" required value={Number.isFinite(row.weight) ? row.weight : ''} onChange={e => setRows(rows.map((item, index) => index === i ? { ...item, weight: e.target.valueAsNumber } : item))} /></label>
          <button type="button" aria-label={`移除子策略 ${i + 1}`} className="btn btn-ghost" disabled={rows.length <= 2} onClick={() => setRows(rows.filter((_, index) => index !== i))}><X size={15} /></button>
        </div>)}
        <button type="button" className="btn btn-ghost" disabled={rows.length >= 6} onClick={() => setRows([...rows, { key: '', weight: 25 }])}><Plus size={14} /> 添加子策略</button>
        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
          <label className="field"><span>配置与再平衡</span><select value={rebalance} onChange={e => setRebalance(e.target.value as ComboRun['rebalance'])}>{rebalanceModes.map(([value, text]) => <option key={value} value={value}>{text}</option>)}</select></label>
          <label className="field"><span>起始日（可选）</span><input type="date" value={period.from} onChange={e => setPeriod({ ...period, from: e.target.value })} /></label>
          <label className="field"><span>结束日（可选）</span><input type="date" value={period.to} onChange={e => setPeriod({ ...period, to: e.target.value })} /></label>
          <label className="field"><span>样本外起始日</span><input type="date" value={period.split} onChange={e => setPeriod({ ...period, split: e.target.value })} /></label>
          <label className="field" title="母组合再平衡按双边成交额收取；同时作为温度计子策略自身的交易成本"><span>交易成本（bp）</span><input type="number" min={0} max={200} step={1} value={period.costBps ?? 0} onChange={e => setPeriod({ ...period, costBps: Math.min(200, Math.max(0, e.target.valueAsNumber || 0)) })} /></label>
        </div>
      </fieldset>
      <p className="muted small">初始权重按比例归一化。逆波动率使用最近 60 个共同交易日收益，至少积累 20 个收益样本后生效。母组合再平衡不另扣费用。</p>
      {error && <ErrorState error={error} />}
    </form>
    {result && <BacktestConclusion conclusion={backtestConclusion({
      subject: '这个组合', from: result.summary.from || result.dates[0], to: result.summary.to || result.dates.at(-1), cagr: result.summary.cagr, maxDD: result.summary.maxDD,
      insufficient: isInsufficient(result),
    })} />}
    {result && <BacktestSufficiencyNotice value={result} />}
    {result && <ComboReport result={result} />}
  </div>
}

function ComboReport({ result }: { result: ComboResult }) {
  useTheme()
  const { dates, members, comparison } = result
  const labels = members.map((member, i) => members.filter(item => item.name === member.name).length > 1 ? `${i + 1}. ${member.name}` : member.name)
  const equity = [{ type: 'line', name: '母组合', data: result.equity, showSymbol: false, lineStyle: { width: 2.5 }, emphasis: { focus: 'series' } },
    ...members.map((member, i) => ({ type: 'line', name: labels[i], data: member.equity, showSymbol: false, lineStyle: { width: 1.1 }, emphasis: { focus: 'series' } }))]
  return <>
    <ResearchReportActions report={comboReport(result)} />
    <section className="panel space-y-2 p-3">
      <div className="flex flex-wrap items-baseline justify-between gap-2"><strong>净值与回撤</strong><span className="muted small mono">{dates[0]} – {dates.at(-1)} · {dates.length} 个共同交易日 · 再平衡 {result.rebalances} 次{result.costBps ? ` · 累计交易成本 ${signedPct(-(result.totalCost ?? 0))}（${result.costBps}bp）` : ''}</span></div>
      <EChart height={284} option={{ tooltip: { trigger: 'axis' }, legend: { type: 'scroll', top: 2 }, grid: { left: 48, right: 18, top: 34, bottom: 24 },
        xAxis: { type: 'category', data: dates, boundaryGap: false }, yAxis: { type: 'value', scale: true }, series: equity }} />
      <EChart height={132} option={{ tooltip: { trigger: 'axis', valueFormatter: (value: unknown) => signedPct(Number(value)) }, grid: { left: 48, right: 18, top: 6, bottom: 22 },
        xAxis: { type: 'category', data: dates, boundaryGap: false }, yAxis: { type: 'value', axisLabel: { formatter: (value: number) => signedPct(value, 0) } },
        series: [{ type: 'line', name: '母组合回撤', data: result.drawdown, showSymbol: false, lineStyle: { color: cssVar('--accent') }, areaStyle: { opacity: 0.16 } }] }} />
    </section>
    <section className="panel space-y-2 p-3">
      <div className="flex flex-wrap justify-between gap-2"><strong>样本内外表现</strong><span className="small muted">样本外起始日 {result.split}</span></div>
      <div className="table-scroll"><table className="table static"><thead><tr><th>样本</th><th>区间</th><th className="num">累计收益</th><th className="num">年化收益</th><th className="num">夏普</th><th className="num">最大回撤</th></tr></thead><tbody>
        <MetricRow label="全区间" metrics={result.summary} />
        <MetricRow label="样本内" metrics={result.inSample} />
        <MetricRow label="样本外" metrics={result.outSample} />
      </tbody></table></div>
      <div className="flex flex-wrap gap-x-4 gap-y-1 small">
        <span>夏普差值 {metricNumber(comparison.sharpeDelta)}{comparison.sharpeMember && ` · 对照 ${comparison.sharpeMember}`}</span>
        <span>最大回撤改善 {fmtNumber((comparison.drawdownDelta ?? 0) * 100,2)} 个百分点 · 对照 {comparison.drawdownMember}</span>
      </div>
    </section>
    <section className="panel space-y-2 p-3">
      <div className="flex flex-wrap justify-between gap-2"><strong>子策略日收益相关性</strong><span className="small muted">Pearson · 共同交易日</span></div>
      <div className="table-scroll"><table className="table static corr"><thead><tr><th>子策略</th>{labels.map(label => <th key={label}>{label}</th>)}<th>初始权重</th><th>期末权重</th><th title="逐日（上一日权重 × 当日收益）累计，合计减去交易成本等于母组合累计收益">收益贡献</th></tr></thead>
        <tbody>{labels.map((label, i) => <tr key={label}><th scope="row">{label}</th>{result.correlation[i].map((value, j) => <td key={labels[j]} className="num mono">{metricNumber(value)}</td>)}
          <td className="num mono">{signedPct(result.initialWeights[i])}</td><td className="num mono">{signedPct(result.finalWeights[i])}</td><td className="num mono">{signedPct(result.contributions?.[i])}</td></tr>)}</tbody>
      </table></div>
    </section>
    <section className="panel space-y-2 p-3">
      <div className="flex flex-wrap justify-between gap-2"><strong>分年度收益</strong><span className="small muted">对照 {comparison.benchmarkMember}</span></div>
      <div className="table-scroll"><table className="table static"><thead><tr><th>年份</th><th className="num">母组合</th><th className="num">对照</th><th className="num">超额</th><th className="num">最大回撤</th></tr></thead><tbody>
        {result.yearly.map(year => <tr key={year.year}><td>{year.year}</td><td className="num mono">{signedPct(year.return)}</td><td className="num mono">{signedPct(year.benchmark)}</td><td className="num mono">{signedPct(year.excess)}</td><td className="num mono">{signedPct(year.maxDD)}</td></tr>)}
      </tbody></table></div>
    </section>
  </>
}

function MetricRow({ label, metrics }: { label: string; metrics?: ComboMetrics }) {
  return <tr><td>{label}</td><td className="nowrap">{metrics ? `${metrics.from} – ${metrics.to}` : '—'}</td><td className="num mono">{signedPct(metrics?.totalRet)}</td>
    <td className="num mono">{signedPct(metrics?.cagr)}</td><td className="num mono">{metricNumber(metrics?.sharpe ?? null)}</td><td className="num mono">{signedPct(metrics?.maxDD)}</td></tr>
}
