import { useState } from 'react'
import { api, type CustomBacktestResult, type CustomRule, type CustomSpec, type CustomStrategyItem, type ScanAxis, type ScanResult, type YearlyStat } from './api'
import EChart from './EChart'

const pct = (n: number) => `${(n * 100).toFixed(1)}%`

export function StrategyYearly({ years }: { years: YearlyStat[] }) {
  if (!years.length) return null
  return <section className="panel p-4">
    <h2 className="mt-0 text-base font-semibold">分年度收益</h2>
    <div className="table-scroll"><table className="table static"><thead><tr><th>年度</th><th>策略</th><th>基准</th><th>超额</th><th>最大回撤</th></tr></thead><tbody>
      {years.map((row) => <tr key={row.year}><th scope="row">{row.year}</th><td>{pct(row.return)}</td><td>{pct(row.benchmark)}</td><td>{pct(row.excess)}</td><td>{pct(row.maxDD)}</td></tr>)}
    </tbody></table></div>
  </section>
}

const labels = { return: '收益', sharpe: '夏普比率', maxDD: '最大回撤' }
type ScanOption = Omit<ScanAxis, 'values'> & { key: string; label: string; condition?: CustomRule }
type Compared = { id: number; name: string; result: CustomBacktestResult }

function axesFor(spec: CustomSpec): ScanOption[] {
  const options: ScanOption[] = [
    { key: 'stopLossPct', label: '止损百分比', field: 'stopLossPct' },
    { key: 'takeProfitPct', label: '止盈百分比', field: 'takeProfitPct' },
    { key: 'trailingPct', label: '移动止盈百分比', field: 'trailingPct' },
  ]
  for (const [side, rules, label] of [['buy', spec.buyRules, '买入'], ['sell', spec.sellRules, '卖出']] as const) {
    rules.forEach((rule, index) => {
      for (const [field, fieldLabel] of [['param1', '周期一'], ['param2', '周期二'], ['value', '阈值']] as const) {
        if (rule[field] === undefined || (field !== 'value' && !rule[field])) continue
        options.push({ key: `${side}-${index}-${field}`, label: `${label}条件 ${index + 1} · ${fieldLabel}`, side, rule: index, field, condition: rule })
      }
    })
  }
  return options
}

export default function StrategyDiagnostics({ spec, saved }: { spec: CustomSpec; saved: CustomStrategyItem[] }) {
  const options = axesFor(spec)
  const [x, setX] = useState<ScanOption>()
  const [y, setY] = useState<ScanOption>()
  const [xValues, setXValues] = useState('4, 6, 8, 10, 12')
  const [yValues, setYValues] = useState('5, 10, 15, 20')
  const [metric, setMetric] = useState<keyof typeof labels>('return')
  const [scan, setScan] = useState<{ result: ScanResult; axisLabels: string[] } | null>(null)
  const [ids, setIDs] = useState<number[]>([])
  const [compared, setCompared] = useState<Compared[]>([])
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')

  // 条件删除会改变索引，需要按条件本身确认扫描轴仍指向同一条规则。
  const currentOption = (selected?: ScanOption) => options.find((option) =>
    selected && option.side === selected.side && option.field === selected.field && option.condition === selected.condition,
  )
  const effectiveX = currentOption(x) ?? options[0]
  const selectedY = currentOption(y)
  const effectiveY = selectedY?.key === effectiveX.key ? undefined : selectedY

  const runScan = async () => {
    const inputs: [ScanOption, string][] = [[effectiveX, xValues]]
    if (effectiveY) inputs.push([effectiveY, yValues])
    const axes: ScanAxis[] = []
    const axisLabels: string[] = []
    for (const [option, text] of inputs) {
      const values = text.split(/[,，、\s]+/).filter(Boolean).map(Number)
      if (values.length < 2 || values.length > 12 || !values.every(Number.isFinite)) {
        setError('每个参数填写 2–12 个数值，以逗号或空格分隔')
        return
      }
      axes.push({ field: option.field, side: option.side, rule: option.rule, values })
      axisLabels.push(option.label)
    }
    setBusy('scan')
    setError('')
    try { setScan({ result: await api.scanCustomBacktest(spec, axes), axisLabels }) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy('') }
  }
  const compare = async () => {
    setBusy('compare')
    setError('')
    try {
      const chosen = saved.filter((item) => ids.includes(item.id))
      setCompared(await Promise.all(chosen.map(async (item) => ({ id: item.id, name: item.name, result: (await api.runCustomBacktest(item.spec)).result }))))
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy('') }
  }
  const values = scan?.result.cells.flatMap((row) => row.map((cell) => cell[metric])) ?? []
  const low = Math.min(...values)
  const high = Math.max(...values)
  const calendar = [...new Set(compared.flatMap(({ result }) => result.dates ?? []))].sort()

  return <section className="panel p-4">
    <h2 className="mt-0 text-base font-semibold">策略稳健性检验</h2>
    {error && <div className="error" role="alert">{error}</div>}
    <h3 className="mt-3 text-sm font-semibold">参数扫描</h3>
    <div className="flex flex-wrap items-end gap-3 text-xs">
      <label className="grid gap-1">横轴参数<select value={effectiveX.key} onChange={(e) => {
        setX(options.find((o) => o.key === e.target.value))
        if (effectiveY?.key === e.target.value) setY(undefined)
      }}>{options.map((o) => <option key={o.key} value={o.key}>{o.label}</option>)}</select></label>
      <label className="grid gap-1">横轴取值<input value={xValues} onChange={(e) => setXValues(e.target.value)} /></label>
      <label className="grid gap-1">纵轴参数<select value={effectiveY?.key ?? ''} onChange={(e) => setY(options.find((o) => o.key === e.target.value))}><option value="">单参数扫描</option>{options.filter((o) => o.key !== effectiveX.key).map((o) => <option key={o.key} value={o.key}>{o.label}</option>)}</select></label>
      {effectiveY && <label className="grid gap-1">纵轴取值<input value={yValues} onChange={(e) => setYValues(e.target.value)} /></label>}
      <button type="button" className="btn" disabled={!!busy} onClick={runScan}>{busy === 'scan' ? '扫描中…' : '运行扫描'}</button>
    </div>
    {scan && <div className="mt-3 grid gap-2 text-xs">
      <label className="justify-self-start">热力图指标 <select value={metric} onChange={(e) => setMetric(e.target.value as keyof typeof labels)}>
        {Object.entries(labels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
      </select></label>
      <div className="table-scroll"><table className="table static"><caption>{scan.axisLabels.join(' × ')}</caption><thead><tr><th>参数值</th>{scan.result.axes[0].values.map((value) => <th key={value}>{value}</th>)}</tr></thead><tbody>
        {scan.result.cells.map((row, index) => <tr key={index}><th scope="row">{scan.result.axes[1]?.values[index] ?? '结果'}</th>{row.map((cell, column) => <td key={column} style={{ backgroundColor: `color-mix(in srgb, var(--accent) ${high > low ? 7 + (cell[metric] - low) / (high - low) * 27 : 12}%, var(--panel))` }}>{metric === 'sharpe' ? cell[metric].toFixed(2) : pct(cell[metric])}</td>)}</tr>)}
      </tbody></table></div>
    </div>}
    <h3 className="mt-5 text-sm font-semibold">已保存策略对比</h3>
    <div className="flex flex-wrap items-center gap-3 text-xs">
      {saved.length < 2 && <span className="muted">保存至少两条策略后可对比。</span>}
      {saved.map((item) => <label className="flex items-center gap-1.5" key={item.id}><input type="checkbox" checked={ids.includes(item.id)} disabled={ids.length >= 4 && !ids.includes(item.id)} onChange={(e) => setIDs(e.target.checked ? [...ids, item.id] : ids.filter((id) => id !== item.id))} />{item.name}</label>)}
      <button type="button" className="btn" disabled={!!busy || saved.filter((item) => ids.includes(item.id)).length < 2} onClick={compare}>{busy === 'compare' ? '对比中…' : '对比已选策略'}</button>
    </div>
    {compared.length > 0 && <>
      <EChart height={270} option={{ legend: {}, tooltip: { trigger: 'axis' }, xAxis: { type: 'category', data: calendar }, yAxis: { type: 'value', scale: true }, series: compared.map(({ name, result }) => {
        const byDate = new Map((result.dates ?? []).map((date, index) => [date, result.equity[index]]))
        return { name, type: 'line', showSymbol: false, data: calendar.map((date) => byDate.get(date) ?? null) }
      }) }} />
      <div className="table-scroll"><table className="table static"><thead><tr><th>策略</th><th>实际区间</th><th>收益</th><th>夏普</th><th>最大回撤</th></tr></thead><tbody>{compared.map(({ id, name, result }) => <tr key={id}><th scope="row">{name}</th><td>{result.from} 至 {result.to}</td><td>{pct(result.summary.totalRet)}</td><td>{result.summary.sharpe.toFixed(2)}</td><td>{pct(result.summary.maxDD)}</td></tr>)}</tbody></table></div>
    </>}
  </section>
}
