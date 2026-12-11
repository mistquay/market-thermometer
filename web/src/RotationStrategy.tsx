import { fmtNumber } from './fmt'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Play, Plus, Save, Trash2 } from 'lucide-react'
import { api, type CustomStrategyItem, type RotationResult, type RotationSpec, type Sufficiency } from './api'
import { BacktestSufficiencyNotice } from './BacktestSufficiencyNotice'
import { backtestConclusion } from './backtestConclusion'
import { BacktestConclusion } from './ui/BacktestConclusion'
import { Delta } from './ui/Delta'
import { Panel } from './ui/Panel'
import { isInsufficient } from './ui/stateViewsModel'
import EChart, { type EChartsOption } from './EChart'
import BacktestVisuals from './BacktestVisuals'
import { useChartTheme } from './hooks/useChartTheme'
import { useConfirm, useToast } from './ui/Feedback'
import StrategyWatch, { strategySignalLabel } from './StrategyWatch'
import StrategyRebalance from './StrategyRebalance'
import { RotationDiagnostics } from './StrategyDiagnostics'
import TradeDetails from './TradeDetails'
import ResearchReportActions from './ResearchReport'
import { strategyReport } from './researchReports'
import { ErrorState } from './ui/StateViews'

const defaults: RotationSpec = {
  universe: ['510300', '159915', '588000'], lookback: 20, factor: 'roc', frequency: 'weekly', every: 5,
  top: 1, weighting: 'equal', filter: 'positive', filterMA: 60, safeAsset: '511010',
  costBps: 5, from: '2018-01-01', to: '', split: '2023-01-01',
}
const templates: { name: string; spec: RotationSpec }[] = [
  { name: '大小盘动量轮动', spec: defaults },
  { name: '股债金全天候动量', spec: { ...defaults, universe: ['510300', '511010', '518880'], safeAsset: '', factor: 'sharpe', weighting: 'inverse_vol', frequency: 'monthly', top: 2 } },
  { name: '红利＋成长双轮驱动', spec: { ...defaults, universe: ['510880', '159915', '588000'], factor: 'slope_r2', filter: 'ma', top: 2 } },
]
const percent = (value: number) => `${fmtNumber(value * 100,1)}%`

export default function RotationStrategy({ initialPool, initialStrategyId }: { initialPool?: string[]; initialStrategyId?: number }) {
  const [spec, setSpec] = useState<RotationSpec>(() => initialPool
    ? { ...defaults, universe: initialPool, safeAsset: initialPool.includes(defaults.safeAsset) ? '' : defaults.safeAsset }
    : defaults)
  const [codes, setCodes] = useState(() => spec.universe.join('、'))
  const [result, setResult] = useState<(Sufficiency & RotationResult) | null>(null)
  const [resultTab, setResultTab] = useState<'summary' | 'visuals'>('summary')
  const [rulesOpen, setRulesOpen] = useState(true)
  const [saved, setSaved] = useState<CustomStrategyItem[]>([])
  const [selected, setSelected] = useState<number | undefined>()
  const [name, setName] = useState(initialPool ? '风格轮动' : templates[0].name)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const toast = useToast()
  const chartTheme = useChartTheme()
  const confirm = useConfirm()

  const applySpec = useCallback((value: RotationSpec, label: string, id?: number) => {
    setSpec(value)
    setCodes(value.universe.join('、'))
    setName(label)
    setSelected(id)
  }, [])
  const inputSpec = () => ({ ...spec, universe: codes.split(/[,，、\s]+/).filter(Boolean), safeAsset: spec.safeAsset.trim() })
  const update = <K extends keyof RotationSpec>(key: K, value: RotationSpec[K]) => setSpec((prev) => ({ ...prev, [key]: value }))
  const loadSaved = useCallback(() => api.customStrategies().then(res => {
    const items = res.items.filter(item => item.spec.rotation)
    setSaved(items)
    return items
  }), [])
  useEffect(() => {
    let active = true
    void loadSaved().then(items => {
      if (!active || !initialStrategyId) return
      const item = items.find(row => row.id === initialStrategyId)
      if (item?.spec.rotation) applySpec(item.spec.rotation, item.name, item.id)
      else setError('该轮动策略已不存在或无法读取。')
    }, (err: Error) => { if (active) setError(err.message) })
    return () => { active = false }
  }, [applySpec, initialStrategyId, loadSaved])

  const run = async (value: RotationSpec) => {
    setBusy('run')
    setError('')
    try { setResult(await api.rotationBacktest(value)) }
    catch (err) { setError(err instanceof Error ? err.message : String(err)) }
    finally { setBusy('') }
  }
  const save = async () => {
    setBusy('save')
    setError('')
    try {
      const res = await api.saveCustomStrategy({ id: selected, name, spec: { rotation: inputSpec() } })
      setSelected(res.id)
      await loadSaved()
      toast.success('轮动策略已保存')
    } catch (err) { setError(err instanceof Error ? err.message : String(err)) }
    finally { setBusy('') }
  }
  const remove = async () => {
    if (!selected || !await confirm({ title: '删除轮动策略', message: `删除「${name}」？`, confirmText: '删除', danger: true })) return
    setBusy('delete')
    setError('')
    try { await api.deleteCustomStrategy(selected); setSelected(undefined); await loadSaved() }
    catch (err) { setError(err instanceof Error ? err.message : String(err)) }
    finally { setBusy('') }
  }

  const legend = useMemo(() => ({ type: 'scroll', top: 2, left: 8, right: 12, textStyle: { color: chartTheme.css('--ink-2') }, pageTextStyle: { color: chartTheme.css('--ink-2') } }), [chartTheme])
  const chart = useMemo<EChartsOption>(() => result ? {
    tooltip: { trigger: 'axis' }, legend, grid: { left: 54, right: 22, top: 44, bottom: 28 },
    xAxis: { type: 'category', data: result.dates }, yAxis: { type: 'value', scale: true },
    series: [{ type: 'line', name: '轮动净值', data: result.equity, showSymbol: false },
      { type: 'line', name: '等权买入持有', data: result.benchEquity, showSymbol: false }],
  } : {}, [result, legend])
  const holdings = useMemo<EChartsOption>(() => result ? {
    tooltip: { trigger: 'axis', valueFormatter: (value: unknown) => percent(Number(value)) },
    legend, grid: { left: 54, right: 22, top: 44, bottom: 28 },
    xAxis: { type: 'category', data: result.dates, boundaryGap: false },
    yAxis: { type: 'value', max: 1, axisLabel: { formatter: percent } },
    series: Object.entries(result.weights).map(([code, values]) => ({
      type: 'line', name: code === 'cash' ? '现金' : code, stack: 'positions', showSymbol: false, step: 'end', areaStyle: {}, data: values,
    })),
  } : {}, [result, legend])
  const invested = useMemo(() => result?.weights.cash?.map(cash => Math.max(0, Math.min(1, 1 - cash))), [result])
  const savedItem = saved.find(item => item.id === selected)
  const summary = [codes || '标的池为空', `${spec.lookback} 日${{ roc: '涨幅', sharpe: '动量／波动率', slope_r2: '趋势斜率 × R²' }[spec.factor]}`,
    spec.frequency === 'days' ? `每 ${spec.every} 个交易日调仓` : spec.frequency === 'weekly' ? '每周调仓' : '每月调仓',
    `前 ${spec.top} 只，${spec.weighting === 'equal' ? '等权' : '逆波动率'}`, spec.safeAsset ? `避险 ${spec.safeAsset}` : '无合格标的时持现金'].join(' · ')

  return <div className="space-y-4">
    <section className="panel space-y-2 p-3" aria-label="轮动策略工具栏">
      <div className="flex flex-wrap items-center gap-2">
        <select aria-label="快捷模板" value="" disabled={!!busy} onChange={(e) => {
          const item = templates.find(t => t.name === e.target.value)
          if (item) { applySpec(item.spec, item.name); void run(item.spec) }
        }}><option value="">选择模板</option>{templates.map(item => <option key={item.name}>{item.name}</option>)}</select>
        <select aria-label="已保存策略" value={selected ?? ''} disabled={!!busy} onChange={(e) => {
          const item = saved.find(row => String(row.id) === e.target.value)
          if (item?.spec.rotation) applySpec(item.spec.rotation, item.name, item.id)
        }}><option value="" disabled>已保存策略</option>{saved.map(item => <option key={item.id} value={item.id}>{item.name}{strategySignalLabel(item) ? ` · ${strategySignalLabel(item)}` : ''}</option>)}</select>
        <button type="button" className="btn" disabled={!!busy} onClick={() => { applySpec(structuredClone(defaults), ''); setResult(null); setRulesOpen(true) }}><Plus size={14} />新建</button>
        <button type="button" className="btn ml-auto" aria-controls="rotation-strategy-rules" aria-expanded={rulesOpen} onClick={() => setRulesOpen(!rulesOpen)}>
          {rulesOpen ? '收起规则，全屏看回测结果' : '展开规则'}
        </button>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <input aria-label="策略名称" value={name} placeholder="策略名称" maxLength={40} onChange={(e) => setName(e.target.value)} className="h-8 min-w-0 grow rounded-lg border border-[var(--line)] bg-[var(--bg-subtle)] px-2 text-xs sm:max-w-72" />
        <button type="button" className="btn" disabled={!!busy || !name.trim()} onClick={save}><Save size={14} />{selected ? '更新策略' : '保存策略'}</button>
        {selected && <button type="button" className="btn btn-ghost" aria-label="删除当前策略" disabled={!!busy} onClick={remove}><Trash2 size={14} /></button>}
        <button type="button" className="btn btn-primary sm:ml-auto" disabled={!!busy} onClick={() => void run(inputSpec())}><Play size={14} />{busy === 'run' ? '回测中…' : '运行回测'}</button>
      </div>
      {!rulesOpen && <p className="m-0 truncate text-xs text-[var(--ink-2)]" title={summary}>{summary}</p>}
    </section>
    <div className={`grid grid-cols-1 gap-4 ${rulesOpen ? 'xl:grid-cols-[300px_minmax(0,1fr)]' : ''}`}>
    <section className="panel self-start p-4" aria-label="轮动条件" id="rotation-strategy-rules" hidden={!rulesOpen}>
      {savedItem && <StrategyWatch key={savedItem.id} item={savedItem} onChanged={() => { void loadSaved().catch((err: Error) => setError(err.message)) }} />}
      <label className="mt-3 grid gap-1 text-xs">标的池<input value={codes} onChange={(e) => setCodes(e.target.value)} /></label>
      <div className="mt-3 grid grid-cols-2 gap-2 text-xs">
        <label className="grid gap-1">动量指标<select value={spec.factor} onChange={(e) => update('factor', e.target.value as RotationSpec['factor'])}><option value="roc">区间涨幅</option><option value="sharpe">动量／波动率</option><option value="slope_r2">趋势斜率 × R²</option></select></label>
        <label className="grid gap-1">回看交易日<input type="number" min={2} max={500} value={spec.lookback} onChange={(e) => update('lookback', +e.target.value)} /></label>
        <label className="grid gap-1">调仓周期<select value={spec.frequency} onChange={(e) => update('frequency', e.target.value as RotationSpec['frequency'])}><option value="weekly">每周</option><option value="monthly">每月</option><option value="days">固定交易日</option></select></label>
        <label className="grid gap-1">持有数量<input type="number" min={1} value={spec.top} onChange={(e) => update('top', +e.target.value)} /></label>
        {spec.frequency === 'days' && <label className="grid gap-1">调仓间隔<input type="number" min={1} max={250} value={spec.every} onChange={(e) => update('every', +e.target.value)} /></label>}
        <label className="grid gap-1">配置权重<select value={spec.weighting} onChange={(e) => update('weighting', e.target.value as RotationSpec['weighting'])}><option value="equal">等权</option><option value="inverse_vol">逆波动率</option></select></label>
        <label className="grid gap-1">单边成本 (bps)<input type="number" min={0} max={200} value={spec.costBps} onChange={(e) => update('costBps', +e.target.value)} /></label>
        <label className="grid gap-1">避险过滤<select value={spec.filter} onChange={(e) => update('filter', e.target.value as RotationSpec['filter'])}><option value="none">关闭</option><option value="positive">动量非负</option><option value="ma">站上均线</option></select></label>
        <label className="grid gap-1">避险 ETF<input placeholder="留空持现金" value={spec.safeAsset} onChange={(e) => update('safeAsset', e.target.value)} /></label>
        {spec.filter === 'ma' && <label className="grid gap-1">避险均线日数<input type="number" min={2} value={spec.filterMA} onChange={(e) => update('filterMA', +e.target.value)} /></label>}
      </div>
      <div className="mt-3 grid gap-2 text-xs">
        <label className="grid gap-1">起始日期<input type="date" value={spec.from} onChange={(e) => update('from', e.target.value)} /></label>
        <label className="grid gap-1">结束日期<input type="date" value={spec.to} onChange={(e) => update('to', e.target.value)} /></label>
        <label className="grid gap-1">样本外起始日期<input type="date" value={spec.split} onChange={(e) => update('split', e.target.value)} /></label>
      </div>
    </section>
    <div className="min-w-0 space-y-4">
      {error && <ErrorState error={error} />}
      {!result && <div className="panel p-5" aria-live="polite">{busy === 'run' ? '正在读取日线并计算轮动表现…' : '选择一套模板，或填写轮动条件后运行。'}</div>}
      {result && <>
        <BacktestConclusion conclusion={backtestConclusion({
          subject: '这个轮动策略', from: result.summary.from || result.dates[0], to: result.summary.to || result.dates.at(-1), cagr: result.summary.cagr, maxDD: result.summary.maxDD,
          base: { label: '等权买入持有这几只', cagr: result.summary.benchCAGR }, insufficient: isInsufficient(result),
        })} />
        <BacktestSufficiencyNotice value={result} />
        <ResearchReportActions report={strategyReport('轮动策略回测报告', `轮动标的 ${result.spec.universe.join('、')}`, result)} />
        <div className="tabs-bar" role="tablist" aria-label="轮动回测结果">
          <button type="button" role="tab" aria-selected={resultTab === 'summary'} className={`tab-btn ${resultTab === 'summary' ? 'on' : ''}`} onClick={() => setResultTab('summary')}>回测明细</button>
          <button type="button" role="tab" aria-selected={resultTab === 'visuals'} className={`tab-btn ${resultTab === 'visuals' ? 'on' : ''}`} onClick={() => setResultTab('visuals')}>专业图表</button>
        </div>
        {resultTab === 'visuals' ? <BacktestVisuals dates={result.dates} equity={result.equity} benchEquity={result.benchEquity} position={invested} label="轮动净值" /> : <>
        <Panel title="轮动净值" subtitle={<>累计换手 {percent(result.turnover)} · 成交调仓 {result.rebalances} 次{result.limitBlocked ? ` · 受涨跌停影响未成交 ${result.limitBlocked} 次` : ''} · 收盘评分，下一交易日成交</>} bodyClassName="grid gap-3 p-3">
          <StrategyRebalance key={JSON.stringify(result.spec)} input={{ spec: { rotation: result.spec } }} />
          <EChart option={chart} height={300} />
          <div className="table-scroll"><table className="table static"><thead><tr><th>区间</th><th className="num">轮动收益</th><th className="num">基准收益</th><th className="num">最大回撤</th><th className="num">夏普</th></tr></thead><tbody>
            {([['全样本', result.summary], ['样本内', result.inSample], ['样本外', result.outSample]] as const).map(([label, row]) => row && <tr key={label}><th scope="row">{label}</th><td className="num"><Delta value={row.totalRet} digits={1} /></td><td className="num"><Delta value={row.benchRet} digits={1} /></td><td className="num">{percent(row.maxDD)}</td><td className="num">{fmtNumber(row.sharpe,2)}</td></tr>)}
          </tbody></table></div>
        </Panel>
        <Panel title="持仓占比" bodyClassName="p-3"><EChart option={holdings} height={260} /></Panel>
        <Panel title="分年度收益">
          <div className="table-scroll"><table className="table static"><thead><tr><th>年度</th><th className="num">轮动</th><th className="num">基准</th><th className="num">超额</th><th className="num">最大回撤</th></tr></thead><tbody>
            {result.yearly.map((row) => <tr key={row.year}><th scope="row">{row.year}</th><td className="num"><Delta value={row.return} digits={1} /></td><td className="num"><Delta value={row.benchmark} digits={1} /></td><td className="num"><Delta value={row.excess} digits={1} /></td><td className="num">{percent(row.maxDD)}</td></tr>)}
          </tbody></table></div>
        </Panel>
        <TradeDetails trades={result.trades ?? []} filename="rotation-trades.csv" />
        </>}
      </>}
      <div hidden={!rulesOpen}><RotationDiagnostics spec={inputSpec()} /></div>
    </div>
    </div>
  </div>
}
