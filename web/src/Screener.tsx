import { fmtNumber } from './fmt'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { BookmarkPlus, CandlestickChart, ChevronLeft, ChevronRight, Download, Filter, History, RefreshCw, RotateCcw, Star, Wallet, X } from 'lucide-react'
import { api, ApiError, type FactorWeights, type ScreenerPreset, type ScreenerResp, type ScreenerRow } from './api'
import { useConfirm, useToast } from './ui/Feedback'
import { SetAlertButton } from './PriceAlerts'
import ScreenerFactors, { DEFAULT_FACTOR_WEIGHTS, FACTORS } from './ScreenerFactors'
import DataTable, { type DataColumn } from './ui/DataTable'

type FilterState = {
  kind: 'stock' | 'fund' | 'all'
  q: string
  asOf: string
  roeMin: string
  divYieldMin: string
  profitYoYMin: string
  debtRatioMax: string
  vol20Max: string
  peMin: string
  peMax: string
  pbMin: string
  pbMax: string
  pePctMax: string
  pbPctMax: string
  mvMin: string
  mvMax: string
  amtMin: string
  aboveMa200: '' | '1' | '0'
  watched: boolean
  ret20Min: string
  ret20Max: string
  sort: string
  desc: '1' | '0'
  limit: number
  factorWeights?: FactorWeights
}

const INIT: FilterState = {
  kind: 'stock',
  q: '',
  asOf: '',
  roeMin: '', divYieldMin: '', profitYoYMin: '', debtRatioMax: '', vol20Max: '',
  peMin: '',
  peMax: '',
  pbMin: '',
  pbMax: '',
  pePctMax: '',
  pbPctMax: '',
  mvMin: '50',
  mvMax: '',
  amtMin: '',
  aboveMa200: '',
  watched: false,
  ret20Min: '',
  ret20Max: '',
  sort: 'mv',
  desc: '1',
  limit: 200,
}

const PRESETS: { id: string; label: string; patch: Partial<FilterState> }[] = [
  { id: 'dividend-low-vol', label: '高股息红利低波', patch: { divYieldMin: '3', vol20Max: '25', sort: 'divYieldTtm', desc: '1' } },
  { id: 'garp', label: 'GARP 成长价值', patch: { roeMin: '10', profitYoYMin: '10', peMin: '0', peMax: '25', debtRatioMax: '65', sort: 'profitYoY', desc: '1' } },
  { id: 'big-value', label: '大盘低估值 (市值≥200亿 · PE≤15)', patch: { kind: 'stock', mvMin: '200', peMin: '0', peMax: '15', pePctMax: '', pbMax: '', aboveMa200: '', sort: 'pe', desc: '0' } },
  { id: 'low-pct', label: '历史低位估值 (5Y PE分位≤20%)', patch: { kind: 'stock', mvMin: '100', peMin: '0', peMax: '', pePctMax: '20', pbMax: '', aboveMa200: '', sort: 'pePct', desc: '0' } },
  { id: 'ma200-up', label: '站上 MA200 强势 (市值≥100亿)', patch: { kind: 'stock', mvMin: '100', peMin: '', peMax: '', pePctMax: '', pbMax: '', aboveMa200: '1', sort: 'ret20', desc: '1' } },
  { id: 'deep-pb', label: '深度破净 (PB≤0.8 · PE>0)', patch: { kind: 'stock', mvMin: '50', peMin: '0', peMax: '', pePctMax: '', pbMin: '0', pbMax: '0.8', aboveMa200: '', sort: 'pb', desc: '0' } },
  { id: 'etf-mom', label: '场内 ETF 动量榜', patch: { kind: 'fund', mvMin: '', peMin: '', peMax: '', pePctMax: '', pbMin: '', pbMax: '', aboveMa200: '', sort: 'ret20', desc: '1' } },
]

const HIST_DATES = [
  { date: '', label: '最新实时截面' },
  { date: '2024-09-18', label: '2024-09-18 行情启动前' },
  { date: '2024-02-05', label: '2024-02-05 情绪冰点日' },
  { date: '2022-10-31', label: '2022-10-31 历史低谷' },
]

const reportCalendar = new Intl.DateTimeFormat('en-US', { timeZone: 'Asia/Shanghai', year: 'numeric', month: 'numeric' })

function endedReportQuarters(now: Date) {
  const parts = reportCalendar.formatToParts(now)
  const year = Number(parts.find((p) => p.type === 'year')?.value)
  const month = Number(parts.find((p) => p.type === 'month')?.value)
  const quarterStartMonth = Math.floor((month - 1) / 3) * 3
  return Array.from({ length: 24 }, (_, i) => new Date(Date.UTC(year, quarterStartMonth - 3 * i, 0)).toISOString().slice(0, 10))
}

const inputCls =
  'h-8.5 w-full rounded-lg border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2.5 text-xs mono text-[var(--ink)] placeholder:text-[var(--ink-3)] focus:border-[var(--accent)] focus:ring-2 focus:ring-[var(--accent-soft)] focus:outline-none'

const fmtPct = (v: number | null | undefined) =>
  v == null ? '—' : <span className={v > 0 ? 'up' : v < 0 ? 'down' : ''}>{`${v > 0 ? '+' : ''}${fmtNumber(v * 100,1)}%`}</span>

function ValPctCell({ value, factor = false }: { value: number | null; factor?: boolean }) {
  if (value === null) return <span className="muted">—</span>
  const color = factor ? 'var(--accent)' : value <= 25 ? 'var(--t-cold-2)' : value >= 75 ? 'var(--t-hot-2)' : 'var(--ink-2)'
  return (
    <div className="ml-auto flex w-14 flex-col items-end gap-0.5">
      <span className="mono text-xs font-medium" style={{ color }}>
        {fmtNumber(value,0)}{!factor && '%'}
      </span>
      <div className="h-1 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
        <div className="h-full rounded-full" style={{ width: `${Math.min(100, Math.max(0, value))}%`, background: color }} />
      </div>
    </div>
  )
}

export default function Screener() {
  const [f, setF] = useState<FilterState>(INIT)
  const [activePreset, setActivePreset] = useState<string>('')
  const [customPresets, setCustomPresets] = useState<ScreenerPreset[]>([])
  const [savingOpen, setSavingOpen] = useState(false)
  const [presetName, setPresetName] = useState('')
  const [data, setData] = useState<ScreenerResp | null>(null)
  const [busy, setBusy] = useState(false)
  const [fundamentalBusy, setFundamentalBusy] = useState(false)
  const [fundamentalFrom, setFundamentalFrom] = useState('')
  const reportQuarters = endedReportQuarters(new Date())
  const reportFrom = reportQuarters.includes(fundamentalFrom) ? fundamentalFrom : ''
  const [error, setError] = useState('')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [topN, setTopN] = useState(20)
  const [applyingTop, setApplyingTop] = useState(false)
  const mounted = useRef(false)
  const requestNumber = useRef(0)
  const appliedFilters = useRef('')
  const toast = useToast()
  const confirm = useConfirm()

  const loadPresets = useCallback(() => {
    api.screenerPresets().then((r) => setCustomPresets(r.items ?? []), () => {})
  }, [])

  useEffect(() => {
    loadPresets()
  }, [loadPresets])

  const run = useCallback((st: FilterState, refresh = false) => {
    const request = ++requestNumber.current
    setBusy(true)
    setError('')
    const params: Record<string, string> = { kind: st.kind, sort: st.sort, desc: st.desc, limit: String(st.limit) }
    if (st.factorWeights) {
      if (!FACTORS.some(({ key }) => st.factorWeights![key] > 0)) {
        setError('至少一个因子权重须大于 0。')
        setData(null)
        setBusy(false)
        return
      }
      params.factorWeights = JSON.stringify(st.factorWeights)
    }
    if (st.q.trim()) params.q = st.q.trim()
    if (st.asOf) params.asOf = st.asOf
    for (const key of ['roeMin', 'divYieldMin', 'profitYoYMin', 'debtRatioMax', 'vol20Max'] as const) {
      if (st[key]) params[key] = st[key]
    }
    if (st.peMin) params.peMin = st.peMin
    if (st.peMax) params.peMax = st.peMax
    if (st.pbMin) params.pbMin = st.pbMin
    if (st.pbMax) params.pbMax = st.pbMax
    if (st.pePctMax) params.pePctMax = st.pePctMax
    if (st.pbPctMax) params.pbPctMax = st.pbPctMax
    if (st.mvMin) params.mvMin = st.mvMin
    if (st.mvMax) params.mvMax = st.mvMax
    if (st.amtMin) params.amtMin = st.amtMin
    if (st.aboveMa200) params.aboveMa200 = st.aboveMa200
    if (st.watched) params.watched = '1'
    if (st.ret20Min) params.ret20Min = st.ret20Min
    if (st.ret20Max) params.ret20Max = st.ret20Max
    if (refresh) params.refresh = '1'
    api
      .screener(params)
      .then(
        (res) => {
          if (request !== requestNumber.current) return
          appliedFilters.current = JSON.stringify(st)
          setData(res)
          setPage(1)
        },
        (e: Error) => { if (request === requestNumber.current) setError(e.message) },
      )
      .finally(() => { if (request === requestNumber.current) setBusy(false) })
  }, [])

  useEffect(() => {
    if (!mounted.current) {
      mounted.current = true
      run(f)
      return
    }
    const t = window.setTimeout(() => run(f), 320)
    return () => window.clearTimeout(t)
  }, [f, run])

  const syncFundamentals = async () => {
    setFundamentalBusy(true)
    setError('')
    try { await api.syncFundamentals(reportFrom); toast.success('财报同步已启动，可在数据同步页查看进度') }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setFundamentalBusy(false) }
  }

  const patchFilter = (patch: Partial<FilterState>, clearPreset = true) => {
    if (clearPreset) setActivePreset('')
    setF((cur) => ({ ...cur, ...patch }))
  }

  const applyPreset = (id: string, patch: Partial<FilterState>) => {
    const next = { ...INIT, asOf: f.asOf, ...patch }
    setActivePreset(id)
    setF(next)
  }

  const saveCurrentPreset = async () => {
    const nm = presetName.trim()
    if (!nm) return
    try {
      const { asOf: _ignore, ...rest } = f
      const saved = await api.saveScreenerPreset(nm, JSON.stringify(rest))
      toast.success(`已收藏选股方案「${saved.name}」`)
      setPresetName('')
      setSavingOpen(false)
      setActivePreset(`custom:${saved.id}`)
      loadPresets()
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : String(e))
    }
  }

  const removeCustomPreset = async (p: ScreenerPreset, e: React.MouseEvent) => {
    e.stopPropagation()
    const ok = await confirm({ title: '移除选股方案', message: `移除收藏的选股方案「${p.name}」？`, confirmText: '移除', danger: true })
    if (!ok) return
    try {
      await api.deleteScreenerPreset(p.id)
      toast.success(`已移除选股方案「${p.name}」`)
      if (activePreset === `custom:${p.id}`) setActivePreset('')
      loadPresets()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  const resetFilter = () => {
    setActivePreset('')
    setF(INIT)
  }

  const toggleSort = (key: string) => {
    setF((cur) => ({ ...cur, sort: key, desc: cur.sort === key && cur.desc === '1' ? '0' : '1' }))
  }

  const toggleWatch = (r: ScreenerRow, e: React.MouseEvent) => {
    e.stopPropagation()
    const op = r.watched ? api.unwatchStock(r.kind, r.code) : api.watchStock(r.kind, r.code)
    op.then(
      () => {
        toast.success(r.watched ? `已取消自选 ${r.code} ${r.name || ''}` : `已加入自选 ${r.code} ${r.name || ''}`)
        setData((cur) =>
          cur
            ? {
                ...cur,
                watched: (cur.watched ?? 0) + (r.watched ? -1 : 1),
                items: cur.items.map((x) => (x.kind === r.kind && x.code === r.code ? { ...x, watched: !x.watched } : x)),
              }
            : cur,
        )
      },
      (err: Error) => toast.error(err.message),
    )
  }

  const exportCSV = () => {
    if (!data?.items?.length) return
    const head = ['代码', '类别', '名称', '日期', '收盘价', '总市值(亿)', 'PE(TTM)', '5年PE分位(%)', 'PB', '5年PB分位(%)', '20日涨跌(%)', '60日涨跌(%)', '相对MA200(%)', '成交额(万)', '后20日收益(%)', '后60日收益(%)', '后120日收益(%)']
    if (data.factorWeights) head.push('综合得分', ...FACTORS.map(({ label }) => `${label}得分`))
    const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`
    const rows = data.items.map((r) => [
      r.code,
      r.kind,
      r.name,
      r.date,
      fmtNumber(r.close,2),
      fmtNumber(r.totalMv,2) ?? '',
      fmtNumber(r.peTtm,2) ?? '',
      fmtNumber(r.pePct5Y,1) ?? '',
      fmtNumber(r.pb,2) ?? '',
      fmtNumber(r.pbPct5Y,1) ?? '',
      r.ret20 !== null ? fmtNumber(r.ret20 * 100,2) : '',
      r.ret60 !== null ? fmtNumber(r.ret60 * 100,2) : '',
      r.distMa200 !== null ? fmtNumber(r.distMa200 * 100,2) : '',
      fmtNumber(r.amount,1) ?? '',
      r.ret20Fwd != null ? fmtNumber(r.ret20Fwd * 100,2) : '',
      r.ret60Fwd != null ? fmtNumber(r.ret60Fwd * 100,2) : '',
      r.ret120Fwd != null ? fmtNumber(r.ret120Fwd * 100,2) : '',
      ...(data.factorWeights ? [fmtNumber(r.compositeScore,2) ?? '', ...FACTORS.map(({ key }) => fmtNumber(r.factorScores?.[key],2))] : []),
    ])
    const csv = '\uFEFF' + [head, ...rows].map((line) => line.map(esc).join(',')).join('\n')
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = `screener-${data.asOf || 'export'}.csv`
    a.click()
    window.setTimeout(() => URL.revokeObjectURL(a.href), 0)
    toast.success(`已导出 ${data.items.length} 条筛选结果`)
  }

  const applyTop = async (destination: 'watch' | 'portfolio') => {
    if (!data?.factorWeights || appliedFilters.current !== JSON.stringify(f) || applyingTop) return
    const top = data.items.slice(0, topN)
    if (!top.length) return
    setApplyingTop(true)
    try {
      if (destination === 'watch') {
        const { added } = await api.watchStocks(top.map(({ kind, code }) => ({ kind, code })))
        toast.success(added ? `已加入自选 ${added} 只` : '这些证券均已加入自选')
        const selected = new Set(top.map(row => `${row.kind}:${row.code}`))
        setData(current => current ? { ...current, watched: (current.watched ?? 0) + added,
          items: current.items.map(row => selected.has(`${row.kind}:${row.code}`) ? { ...row, watched: true } : row) } : current)
      } else {
        const pf = await api.savePortfolio({ id: 0, name: `多因子前 ${top.length} 名`, note: `选股截面 ${data.asOf || '最新'}`, start: '', updatedAt: '',
          items: top.map(({ kind, code, name }) => ({ kind, code, name, weight: 1 / top.length })) })
        toast.success(`已创建 ${top.length} 只证券的等权组合`)
        location.hash = `#/portfolio?id=${pf.id}`
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    } finally {
      setApplyingTop(false)
    }
  }

  const sortMark = (key: string) => (f.sort === key ? (f.desc === '1' ? ' ↓' : ' ↑') : '')
  const allItems = data?.items ?? []
  const isBacktest = !!f.asOf
  const isFundOnly = f.kind === 'fund'
  const coverage = data?.fundamentalCoverage
  const showFundamentalColumns = !!coverage?.covered
  const totalPages = Math.max(1, Math.ceil(allItems.length / pageSize))
  const curPage = Math.min(page, totalPages)
  const pageItems = useMemo(
    () => allItems.slice((curPage - 1) * pageSize, curPage * pageSize),
    [allItems, curPage, pageSize],
  )
  const isRanked = Boolean(f.factorWeights && data?.factorWeights)
  const screenerColumns = useMemo<DataColumn<ScreenerRow>[]>(() => {
    const columns: DataColumn<ScreenerRow>[] = [
      { key: 'watch', label: '自选', render: (r) => <button type="button" className="cursor-pointer border-0 bg-transparent p-1 text-[var(--ink-3)] hover:text-[var(--warn)]" title={r.watched ? '取消自选' : '加入自选'} onClick={(e) => toggleWatch(r, e)}><Star className={`h-3.5 w-3.5 ${r.watched ? 'fill-[var(--warn)] text-[var(--warn)]' : ''}`} /></button>, sortable: false },
      { key: 'code', label: '代码 / 名称', render: (r) => <><span className="mono font-medium text-[var(--accent)]">{r.code}</span> <span className="ml-2 font-medium text-[var(--ink)]">{r.name || '—'}</span></>, sortValue: (r) => r.code, sortable: false },
    ]
    if (isRanked) {
      columns.push(
        { key: 'compositeScore', label: '综合得分', render: (r) => <span className="num mono font-semibold text-[var(--accent)]">{fmtNumber(r.compositeScore, 1) ?? '—'}</span>, sortValue: (r) => r.compositeScore, className: 'num', sortable: false },
        ...FACTORS.map(({ key, label, detail }) => ({ key: `factor:${key}`, label, render: (r: ScreenerRow) => <ValPctCell value={r.factorScores?.[key] ?? null} factor />, sortValue: (r: ScreenerRow) => r.factorScores?.[key], className: 'num', width: 92, sortable: false, title: detail } as DataColumn<ScreenerRow>)),
      )
    } else {
      columns.push({ key: 'close', label: isBacktest ? '当时收盘' : '收盘价', render: (r) => <span className="mono">{fmtNumber(r.close, r.kind === 'fund' ? 3 : 2)}</span>, sortValue: (r) => r.close, className: 'num' })
      if (!isFundOnly) {
        columns.push(
          { key: 'mv', label: '总市值(亿)', render: (r) => r.totalMv == null ? '—' : fmtNumber(r.totalMv, 1), sortValue: (r) => r.totalMv, className: 'num mono' },
          { key: 'pe', label: 'PE(TTM)', render: (r) => r.peTtm == null ? '—' : fmtNumber(r.peTtm, 1), sortValue: (r) => r.peTtm, className: 'num mono' },
          { key: 'pePct', label: '5年PE分位', render: (r) => <ValPctCell value={r.pePct5Y} />, sortValue: (r) => r.pePct5Y, className: 'num' },
          { key: 'pb', label: 'PB', render: (r) => r.pb == null ? '—' : fmtNumber(r.pb, 2), sortValue: (r) => r.pb, className: 'num mono' },
          { key: 'pbPct', label: '5年PB分位', render: (r) => <ValPctCell value={r.pbPct5Y} />, sortValue: (r) => r.pbPct5Y, className: 'num' },
        )
        if (showFundamentalColumns) {
          columns.push(...([['roe', 'ROE'], ['divYieldTtm', '股息率'], ['profitYoY', '净利润同比'], ['debtRatio', '负债率']] as const).map(([key, label]) => ({ key, label, render: (r: ScreenerRow) => r[key] == null ? '—' : `${fmtNumber(r[key], 1)}%`, sortValue: (r: ScreenerRow) => r[key], className: 'num mono' })))
        }
      }
      columns.push({ key: 'ret20', label: '前20日', render: (r) => fmtPct(r.ret20), sortValue: (r) => r.ret20, className: 'num mono' })
      if (isBacktest) {
        columns.push(
          { key: 'ret20Fwd', label: '后20日收益', render: (r) => <span className="font-medium">{fmtPct(r.ret20Fwd)}</span>, sortValue: (r) => r.ret20Fwd, className: 'num mono' },
          { key: 'ret60Fwd', label: '后60日收益', render: (r) => <span className="font-medium">{fmtPct(r.ret60Fwd)}</span>, sortValue: (r) => r.ret60Fwd, className: 'num mono' },
          { key: 'ret120Fwd', label: '后120日收益', render: (r) => <span className="font-medium">{fmtPct(r.ret120Fwd)}</span>, sortValue: (r) => r.ret120Fwd, className: 'num mono' },
        )
      } else {
        columns.push(
          { key: 'ret60', label: '60日涨跌', render: (r) => fmtPct(r.ret60), sortValue: (r) => r.ret60, className: 'num mono' },
          { key: 'distMa200', label: '相对MA200', render: (r) => r.distMa200 == null ? '—' : <span className={r.distMa200 >= 0 ? 'up font-medium' : 'down font-medium'}>{r.distMa200 >= 0 ? '+' : ''}{fmtNumber(r.distMa200 * 100, 1)}%</span>, sortValue: (r) => r.distMa200, className: 'num mono' },
          { key: 'amount', label: '成交额(万)', render: (r) => r.amount == null ? '—' : r.amount.toLocaleString('zh-CN', { maximumFractionDigits: 0 }), sortValue: (r) => r.amount, className: 'num mono text-[var(--ink-2)]' },
        )
      }
    }
    columns.push({ key: 'actions', label: '快捷', render: (r) => <div className="inline-flex gap-1" onClick={(e) => e.stopPropagation()}><a href={`#/quote/${r.kind}/${r.code}`} className="btn btn-ghost h-7 px-1.5" title="查看 K 线"><CandlestickChart className="h-3.5 w-3.5" /></a><a href={`#/sim?code=${encodeURIComponent(r.code)}&name=${encodeURIComponent(r.name || '')}`} className="btn btn-ghost h-7 px-1.5" title="带入模拟盘"><Wallet className="h-3.5 w-3.5" /></a></div>, sortable: false })
    return columns
  }, [isBacktest, isFundOnly, isRanked, showFundamentalColumns])

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>选股筛选与历史回测</h1>
          <p className="sub">
            基于 DuckDB 列式引擎秒级扫描全市场估值分位，支持自定义方案收藏与任意历史日期截面选股复盘。
                {data && (
              <span className="muted mono block sm:inline">
                {' '}
                截面 {data.asOf || '—'} · 样本池 {data.universe.toLocaleString()} 只 · 命中 {data.total.toLocaleString()} 只（{data.elapsedMs}ms）
              </span>
            )}
          </p>
        </div>
        <div className="actions flex-wrap">
          <SetAlertButton />
          <button type="button" className="btn" aria-pressed={Boolean(f.factorWeights)} onClick={() => patchFilter({ factorWeights: f.factorWeights ? undefined : DEFAULT_FACTOR_WEIGHTS })}>综合打分模式</button>
          <button className="btn" disabled={!data?.items?.length} onClick={exportCSV}>
            <Download className="h-3.5 w-3.5" />
            导出 CSV
          </button>
          <button
            className="btn"
            disabled={busy}
            onClick={() => run(f, true)}
            title="数据同步完新日线后，点击此处重新汇总全市场涨跌幅、均线与 5 年估值分位快照（约 1 秒）"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? 'animate-spin' : ''}`} />
            刷新选股指标
          </button>
          <button className="btn btn-primary" disabled={busy} onClick={() => run(f)}>
            <Filter className="h-3.5 w-3.5" />
            {busy ? '筛选中…' : '立即筛选'}
          </button>
        </div>
      </div>

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {f.factorWeights && <ScreenerFactors weights={f.factorWeights} onChange={factorWeights => patchFilter({ factorWeights })}
        count={isRanked ? allItems.length : 0} topN={topN} setTopN={setTopN} onWatch={() => void applyTop('watch')} onPortfolio={() => void applyTop('portfolio')}
        pending={busy || applyingTop || appliedFilters.current !== JSON.stringify(f)} neutralFactors={data?.neutralFactors} />}

      {/* 快捷预设药丸 + 自定义收藏 + 历史截面选股栏 */}
      <section className="panel overflow-hidden">
        <div className="flex flex-wrap items-center gap-2 border-b border-[var(--line)] bg-[var(--bg-subtle)] px-4 py-3">
          <span className="text-xs font-semibold text-[var(--ink-2)]">选股方案</span>
          {PRESETS.map((p) => {
            const on = activePreset === p.id
            return (
              <button
                key={p.id}
                type="button"
                aria-pressed={on}
                onClick={() => applyPreset(p.id, p.patch)}
                className={`cursor-pointer rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                  on
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--line-strong)] bg-[var(--panel)] text-[var(--ink-2)] hover:border-[var(--ink-3)] hover:text-[var(--ink)]'
                }`}
              >
                {p.label}
              </button>
            )
          })}

          {customPresets.map((cp) => {
            const key = `custom:${cp.id}`
            const on = activePreset === key
            return (
              <span key={cp.id} className={`inline-flex items-center gap-1.5 rounded-full border px-1.5 py-1 text-xs font-medium transition-colors ${
                  on
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--line-strong)] bg-[var(--panel)] text-[var(--ink)] hover:border-[var(--accent)]'
                }`}
              >
                <button
                  type="button"
                  aria-pressed={on}
                  className="rounded-full px-1.5 py-0.5 text-left"
                  onClick={() => {
                    try {
                      applyPreset(key, JSON.parse(cp.filtersJson))
                    } catch {
                      toast.error(`收藏方案「${cp.name}」的数据已损坏，无法加载`)
                    }
                  }}
                >
                  ★ {cp.name}
                </button>
                <button
                  type="button"
                  onClick={(e) => removeCustomPreset(cp, e)}
                  className="rounded-full p-0.5 text-[var(--ink-3)] hover:text-[var(--bad)]"
                  title="删除收藏方案"
                >
                  <X className="h-3 w-3" />
                </button>
              </span>
            )
          })}

          {savingOpen ? (
            <div className="inline-flex items-center gap-1.5">
              <input
                className="h-7 w-36 rounded-lg border border-[var(--accent)] bg-[var(--panel)] px-2 text-xs text-[var(--ink)] focus:outline-none"
                placeholder="输入方案名回车…"
                autoFocus
                value={presetName}
                onChange={(e) => setPresetName(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') saveCurrentPreset()
                  if (e.key === 'Escape') setSavingOpen(false)
                }}
              />
              <button type="button" className="btn btn-primary h-7 px-2.5 text-xs" onClick={saveCurrentPreset}>
                保存
              </button>
              <button type="button" className="btn btn-ghost h-7 px-2 text-xs" onClick={() => setSavingOpen(false)}>
                取消
              </button>
            </div>
          ) : (
            <button type="button" className="btn h-7 px-2.5 text-xs" onClick={() => setSavingOpen(true)}>
              <BookmarkPlus className="h-3.5 w-3.5 text-[var(--accent)]" />
              收藏当前条件
            </button>
          )}

          <div className="ml-auto flex items-center gap-3">
            <label className="flex cursor-pointer items-center gap-1.5 text-xs font-medium text-[var(--ink)]">
              <input
                type="checkbox"
                className="accent-[var(--accent)]"
                checked={f.watched}
                onChange={(e) => patchFilter({ watched: e.target.checked, mvMin: e.target.checked ? '' : f.mvMin }, false)}
              />
              仅看自选 ({data?.watched ?? 0})
            </label>
            <button type="button" className="btn btn-ghost h-7 px-2 text-xs" onClick={resetFilter} title="重置为默认条件">
              <RotateCcw className="h-3 w-3" />
              重置
            </button>
          </div>
        </div>

        {/* 历史截面回测时间穿梭条 */}
        <div className="flex flex-wrap items-center gap-2.5 border-b border-[var(--line)] bg-[var(--panel)] px-4 py-2.5">
          <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--ink-2)]">
            <History className="h-3.5 w-3.5 text-[var(--accent)]" />
            历史截面选股回测：
          </span>
          {HIST_DATES.map((hd) => (
            <button
              key={hd.label}
              type="button"
              onClick={() => patchFilter({ asOf: hd.date }, false)}
              className={`cursor-pointer rounded-lg border px-2.5 py-1 text-xs transition-colors ${
                f.asOf === hd.date
                  ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                  : 'border-[var(--line)] bg-[var(--bg-subtle)] text-[var(--ink-2)] hover:text-[var(--ink)]'
              }`}
            >
              {hd.label}
            </button>
          ))}
          <input
            type="date"
            value={f.asOf}
            onChange={(e) => patchFilter({ asOf: e.target.value }, false)}
            className="h-7 rounded-lg border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2 text-xs mono text-[var(--ink)]"
            title="指定任意历史交易日验证选股策略后验表现"
          />
          {isBacktest && (
            <span className="text-xs text-[var(--ink-3)]">
              已无未来函数还原当时截面（含退市股防幸存者偏差），并自动统计入选股票后续真实涨跌
            </span>
          )}
        </div>

        <div className="grid grid-cols-1 gap-3.5 p-4 sm:grid-cols-2 lg:grid-cols-4">
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>证券类别</span>
            <select className={inputCls} value={f.kind} onChange={(e) => patchFilter({ kind: e.target.value as FilterState['kind'] })}>
              <option value="stock">A 股股票</option>
              <option value="fund">场内基金（ETF/LOF）</option>
              <option value="all">全部</option>
            </select>
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>代码 / 名称搜索</span>
            <input className={inputCls} placeholder="如 600519 或 银行（自动筛选）" value={f.q} onChange={(e) => patchFilter({ q: e.target.value })} />
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>总市值区间（亿）</span>
            <div className="grid grid-cols-2 gap-2">
              <input className={inputCls} placeholder="最小市值" value={f.mvMin} onChange={(e) => patchFilter({ mvMin: e.target.value })} />
              <input className={inputCls} placeholder="最大市值" value={f.mvMax} onChange={(e) => patchFilter({ mvMax: e.target.value })} />
            </div>
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>MA200 均线位置</span>
            <select className={inputCls} value={f.aboveMa200} onChange={(e) => patchFilter({ aboveMa200: e.target.value as FilterState['aboveMa200'] })}>
              <option value="">不限</option>
              <option value="1">站上 200 日线</option>
              <option value="0">低于 200 日线</option>
            </select>
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>PE (TTM) 区间</span>
            <div className="grid grid-cols-2 gap-2">
              <input className={inputCls} placeholder="最小 PE" value={f.peMin} onChange={(e) => patchFilter({ peMin: e.target.value })} />
              <input className={inputCls} placeholder="最大 PE" value={f.peMax} onChange={(e) => patchFilter({ peMax: e.target.value })} />
            </div>
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>PB 市净率区间</span>
            <div className="grid grid-cols-2 gap-2">
              <input className={inputCls} placeholder="最小 PB" value={f.pbMin} onChange={(e) => patchFilter({ pbMin: e.target.value })} />
              <input className={inputCls} placeholder="最大 PB" value={f.pbMax} onChange={(e) => patchFilter({ pbMax: e.target.value })} />
            </div>
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>5年历史分位上限 (%)</span>
            <div className="grid grid-cols-2 gap-2">
              <input className={inputCls} placeholder="PE分位 ≤%" value={f.pePctMax} onChange={(e) => patchFilter({ pePctMax: e.target.value })} />
              <input className={inputCls} placeholder="PB分位 ≤%" value={f.pbPctMax} onChange={(e) => patchFilter({ pbPctMax: e.target.value })} />
            </div>
          </label>
          <label className="flex flex-col gap-1 text-xs text-[var(--ink-2)]">
            <span>近20日涨跌幅 (%)</span>
            <div className="grid grid-cols-2 gap-2">
              <input className={inputCls} placeholder="最小涨幅%" value={f.ret20Min} onChange={(e) => patchFilter({ ret20Min: e.target.value })} />
              <input className={inputCls} placeholder="最大涨幅%" value={f.ret20Max} onChange={(e) => patchFilter({ ret20Max: e.target.value })} />
            </div>
          </label>
        </div>
      </section>

      {/* 历史截面后验收益统计卡片 */}
      {isBacktest && data?.backtest && (
        <section className="panel overflow-hidden border-[var(--accent)]/40">
          <div className="panel-head border-b border-[var(--line)] bg-[var(--accent-soft)]/35">
            <History className="h-4 w-4 text-[var(--accent)]" />
            <strong>历史选股回测成绩单（{data.backtest.asOf} 买入等权持有表现）</strong>
            <span className="muted text-xs">统计当前筛选命中的前 {allItems.length} 只标的在随后真实交易日的复权表现</span>
          </div>
          <div className="grid grid-cols-1 gap-3.5 p-4 md:grid-cols-3">
            {data.backtest.horizons.map((h) => (
              <div key={h.days} className="rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] p-4">
                <div className="flex items-center justify-between text-xs text-[var(--ink-2)]">
                  <span className="font-semibold text-[var(--ink)]">持有 {h.days} 个交易日</span>
                  <span className="mono text-[var(--ink-3)]">有效样本 {h.sample} 只</span>
                </div>
                <div className="mt-2 flex items-baseline justify-between">
                  <div>
                    <div className="text-[11px] text-[var(--ink-3)]">组合等权均值</div>
                    <div className="text-xl font-bold mono">{fmtPct(h.avgRet)}</div>
                  </div>
                  <div className="text-right">
                    <div className="text-[11px] text-[var(--ink-3)]">上涨胜率</div>
                    <div className="text-lg font-semibold mono text-[var(--ink)]">
                      {h.winRate != null ? `${fmtNumber(h.winRate,1)}%` : '—'}
                    </div>
                  </div>
                </div>
                <div className="mt-2 flex items-center justify-between border-t border-[var(--line)] pt-2 text-[11px] mono text-[var(--ink-2)]">
                  <span>中位数：{fmtPct(h.medianRet)}</span>
                  <span>超额(vs沪深300)：{fmtPct(h.alpha)}</span>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {/* 结果表（吸顶表头 + 分页 + 快捷下单/K线） */}
      {!isFundOnly && <section className="panel p-4" aria-label="基本面与红利">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="m-0 text-sm font-semibold">基本面与红利{coverage?.covered ? <span className="ml-2 text-xs font-normal text-[var(--ink-3)]">财报仅覆盖 {coverage.covered.toLocaleString('zh-CN')} 只（自选 / 持仓 / 市值前 300）</span> : null}</h2>
          <div className="flex flex-wrap items-end gap-2 text-xs">
            <label className="grid gap-1">
              起始报告期
              <select className={inputCls} value={reportFrom} onChange={(e) => setFundamentalFrom(e.target.value)}>
                <option value="">默认最近两季</option>
                {reportQuarters.map((date) => <option key={date} value={date}>{date}</option>)}
              </select>
            </label>
            {(!coverage?.total || showFundamentalColumns) && <button type="button" className="btn" disabled={fundamentalBusy} onClick={syncFundamentals}>同步财报与分红</button>}
          </div>
        </div>
        <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-5">
          {([['roeMin', 'ROE ≥ (%)'], ['divYieldMin', '股息率 ≥ (%)'], ['profitYoYMin', '净利润同比 ≥ (%)'], ['debtRatioMax', '负债率 ≤ (%)'], ['vol20Max', '20日年化波动 ≤ (%)']] as const).map(([field, label]) => (
            <label key={field} className="grid gap-1 text-xs">{label}<input className={inputCls} inputMode="decimal" value={f[field]} onChange={(e) => patchFilter({ [field]: e.target.value })} /></label>
          ))}
        </div>
      </section>}

      {isFundOnly && (
        <div className="notice text-xs" role="status">
          提示：场内 ETF 是一篮子指数/行业基金，本身没有单一上市公司的总市值、PE(TTM) 或 5 年 PE/PB 分位数据，已自动隐藏个股估值列并聚焦价格、区间动量与均线趋势。
        </div>
      )}
      {!isFundOnly && !!coverage?.total && !coverage.covered && (
        <div className="notice flex flex-wrap items-center gap-2 text-xs" role="status">
          <span>财报数据尚未回填（{coverage.covered.toLocaleString('zh-CN')}/{coverage.total.toLocaleString('zh-CN')}）</span>
          <button type="button" className="btn btn-ghost" disabled={fundamentalBusy} onClick={syncFundamentals}>立即回填</button>
        </div>
      )}
      <section className="panel overflow-hidden">
        <div className="p-4 pb-0"><DataTable rows={pageItems} columns={screenerColumns} rowKey={(r) => `${r.kind}-${r.code}`} storageKey="screener" empty="没有符合条件的证券" onRowClick={(r) => { location.hash = `#/quote/${r.kind}/${r.code}` }} sortKey={isRanked ? 'compositeScore' : f.sort} sortDir={isRanked ? 'desc' : f.desc === '1' ? 'desc' : 'asc'} onSortChange={toggleSort} /></div>
        <div className="hidden table-scroll scroll-y" style={{ maxHeight: 620 }}>
          <table className="table">
            <thead>
              <tr>
                <th style={{ width: 34 }}></th>
                <th className="nowrap">代码 / 名称</th>
                {isRanked ? <>
                  <th className="num nowrap" aria-sort="descending">综合得分</th>
                  {FACTORS.map(({ key, label, detail }) => <th key={key} title={detail} className="num nowrap">{label}</th>)}
                </> : <>
                <th className="num nowrap cursor-pointer" onClick={() => toggleSort('close')}>
                  {isBacktest ? '当时收盘' : '收盘价'}
                  {sortMark('close')}
                </th>
                {!isFundOnly && (
                  <>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('mv')}>
                      总市值(亿){sortMark('mv')}
                    </th>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('pe')}>
                      PE(TTM){sortMark('pe')}
                    </th>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('pePct')}>
                      5年PE分位{sortMark('pePct')}
                    </th>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('pb')}>
                      PB{sortMark('pb')}
                    </th>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('pbPct')}>
                      5年PB分位{sortMark('pbPct')}
                    </th>
                    {showFundamentalColumns && ([['roe', 'ROE'], ['divYieldTtm', '股息率'], ['profitYoY', '净利润同比'], ['debtRatio', '负债率']] as const).map(([field, label]) => (
                      <th key={field} className="num nowrap"><button className="btn btn-ghost" onClick={() => toggleSort(field)}>{label}{sortMark(field)}</button></th>
                    ))}
                  </>
                )}
                <th className="num nowrap cursor-pointer" onClick={() => toggleSort('ret20')}>
                  前20日{sortMark('ret20')}
                </th>
                {isBacktest ? (
                  <>
                    <th className="num nowrap text-[var(--accent)]">后20日收益</th>
                    <th className="num nowrap text-[var(--accent)]">后60日收益</th>
                    <th className="num nowrap text-[var(--accent)]">后120日收益</th>
                  </>
                ) : (
                  <>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('ret60')}>
                      60日涨跌{sortMark('ret60')}
                    </th>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('distMa200')}>
                      相对MA200{sortMark('distMa200')}
                    </th>
                    <th className="num nowrap cursor-pointer" onClick={() => toggleSort('amount')}>
                      成交额(万){sortMark('amount')}
                    </th>
                  </>
                )}
                </>}
                <th className="num nowrap">快捷</th>
              </tr>
            </thead>
            <tbody>
              {pageItems.map((r: ScreenerRow) => (
                <tr
                  key={`${r.kind}-${r.code}`}
                  onClick={() => {
                    location.hash = `#/quote/${r.kind}/${r.code}`
                  }}
                >
                  <td>
                    <button
                      type="button"
                      className="cursor-pointer border-0 bg-transparent p-1 text-[var(--ink-3)] hover:text-[var(--warn)]"
                      title={r.watched ? '取消自选' : '加入自选'}
                      onClick={(e) => toggleWatch(r, e)}
                    >
                      <Star className={`h-3.5 w-3.5 ${r.watched ? 'fill-[var(--warn)] text-[var(--warn)]' : ''}`} />
                    </button>
                  </td>
                  <td className="nowrap">
                    <span className="mono font-medium text-[var(--accent)]">{r.code}</span>
                    <span className="ml-2 font-medium text-[var(--ink)]">{r.name || '—'}</span>
                  </td>
                  {isRanked ? <>
                    <td className="num mono font-semibold text-[var(--accent)]">{fmtNumber(r.compositeScore,1) ?? '—'}</td>
                    {FACTORS.map(({ key }) => <td key={key} className="num"><ValPctCell value={r.factorScores?.[key] ?? null} factor /></td>)}
                  </> : <>
                  <td className="num mono nowrap">{fmtNumber(r.close, r.kind === 'fund' ? 3 : 2)}</td>
                  {!isFundOnly && (
                    <>
                      <td className="num mono nowrap">{r.totalMv !== null ? fmtNumber(r.totalMv,1) : '—'}</td>
                      <td className="num mono nowrap">{r.peTtm !== null ? fmtNumber(r.peTtm,1) : '—'}</td>
                      <td className="num nowrap">
                        <ValPctCell value={r.pePct5Y} />
                      </td>
                      <td className="num mono nowrap">{r.pb !== null ? fmtNumber(r.pb,2) : '—'}</td>
                      <td className="num nowrap">
                        <ValPctCell value={r.pbPct5Y} />
                      </td>
                      {showFundamentalColumns && (['roe', 'divYieldTtm', 'profitYoY', 'debtRatio'] as const).map((field) => <td key={field} className="num mono nowrap">{r[field] == null ? '—' : `${fmtNumber(r[field],1)}%`}</td>)}
                    </>
                  )}
                  <td className="num mono nowrap">{fmtPct(r.ret20)}</td>
                  {isBacktest ? (
                    <>
                      <td className="num mono nowrap font-medium">{fmtPct(r.ret20Fwd)}</td>
                      <td className="num mono nowrap font-medium">{fmtPct(r.ret60Fwd)}</td>
                      <td className="num mono nowrap font-medium">{fmtPct(r.ret120Fwd)}</td>
                    </>
                  ) : (
                    <>
                      <td className="num mono nowrap">{fmtPct(r.ret60)}</td>
                      <td className="num mono nowrap">
                        {r.distMa200 === null ? (
                          '—'
                        ) : (
                          <span className={r.distMa200 >= 0 ? 'up font-medium' : 'down font-medium'}>
                            {r.distMa200 >= 0 ? '+' : ''}
                            {fmtNumber(r.distMa200 * 100,1)}%
                          </span>
                        )}
                      </td>
                      <td className="num mono nowrap text-[var(--ink-2)]">
                        {r.amount !== null ? r.amount.toLocaleString('zh-CN', { maximumFractionDigits: 0 }) : '—'}
                      </td>
                    </>
                  )}
                  </>}
                  <td className="num nowrap" onClick={(e) => e.stopPropagation()}>
                    <div className="inline-flex items-center gap-1">
                      <a
                        href={`#/quote/${r.kind}/${r.code}`}
                        className="btn btn-ghost h-7 px-1.5 text-xs"
                        title="查看 K 线与估值"
                      >
                        <CandlestickChart className="h-3.5 w-3.5" />
                      </a>
                      <a
                        href={`#/sim?code=${encodeURIComponent(r.code)}&name=${encodeURIComponent(r.name || '')}`}
                        className="btn btn-ghost h-7 px-1.5 text-xs"
                        title="带入模拟盘下单"
                      >
                        <Wallet className="h-3.5 w-3.5" />
                      </a>
                    </div>
                  </td>
                </tr>
              ))}
              {data && data.items.length === 0 && (
                <tr>
                  <td colSpan={isRanked ? 10 : isFundOnly ? 8 : showFundamentalColumns ? 17 : 13} className="empty">
                    没有符合条件的证券，可尝试放宽市值或估值分位限制。
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>

        {/* 分页条 */}
        {allItems.length > 0 && (
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--line)] bg-[var(--bg-subtle)] px-4 py-2.5 text-xs text-[var(--ink-2)]">
            <span className="mono">
              显示 {(curPage - 1) * pageSize + 1}–{Math.min(curPage * pageSize, allItems.length)} / 共 {allItems.length} 条
              {data && data.total > allItems.length ? `（总命中 ${data.total} 条，按当前排序取前 ${f.limit} 条）` : ''}
            </span>
            <div className="flex items-center gap-2">
              <select
                className="h-7 rounded-md border border-[var(--line-strong)] bg-[var(--panel)] px-2 text-xs text-[var(--ink)]"
                value={pageSize}
                onChange={(e) => {
                  setPageSize(Number(e.target.value))
                  setPage(1)
                }}
              >
                <option value={25}>25 条/页</option>
                <option value={50}>50 条/页</option>
                <option value={100}>100 条/页</option>
              </select>
              <button
                type="button"
                className="btn h-7 px-2 text-xs"
                disabled={curPage <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
              >
                <ChevronLeft className="h-3.5 w-3.5" />
              </button>
              <span className="mono px-1">
                {curPage} / {totalPages}
              </span>
              <button
                type="button"
                className="btn h-7 px-2 text-xs"
                disabled={curPage >= totalPages}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              >
                <ChevronRight className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
