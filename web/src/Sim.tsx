import { fmtNumber } from './fmt'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Plus, RefreshCw, Search, Trash2, Wallet, X } from 'lucide-react'
import { api, ApiError, type PortfolioData, type SecurityHit, type SimAccount, type SimOrder, type SimParams, type SimPlan, type SimView } from './api'
import EChart, { cssVar, type EChartsOption } from './EChart'
import { pct, TIER_TEXT } from './temperature'
import { useTheme } from './theme'
import { useConfirm, useToast } from './ui/Feedback'
import { useLatest } from './hooks/useLatest'
import { SimAttributionPanel, SimFollowPanel } from './SimFollow'
import { SimJournalPanel, SimReview } from './SimJournal'
import DataTable, { type DataColumn } from './ui/DataTable'

const STATUS: Record<string, [string, string]> = {
  pending: ['待成交', 'tag-warn'],
  filled: ['已成交', 'tag-ok'],
  rejected: ['已拒绝', 'tag-bad'],
  expired: ['已过期', 'tag-muted'],
  canceled: ['已撤单', 'tag-muted'],
}
const SOURCE: Record<string, string> = { manual: '手工', rebalance: '组合调仓', strategy: '策略调仓' }
const money = (x: number) => x.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const qtyText = (x: number) => x.toLocaleString('zh-CN', { maximumFractionDigits: 2 })

function dir(x: number) {
  if (Math.abs(x) < 0.005) return ''
  return x > 0 ? 'up' : 'down'
}

export default function Sim() {
  const [accounts, setAccounts] = useState<SimAccount[]>([])
  const [defaults, setDefaults] = useState<SimParams | null>(null)
  const [selected, setSelected] = useState(0)
  const [viewState, setView] = useState<SimView | null>(null)
  const [creating, setCreating] = useState(false)
  const [error, setError] = useState('')
  const confirm = useConfirm()
  const toast = useToast()
  const viewRequest = useLatest()
  const view = viewState?.account.id === selected ? viewState : null

  const loadList = useCallback(() => api.simAccounts().then((r) => {
    setAccounts(r.accounts)
    setDefaults(r.defaults)
    setSelected((cur) => (r.accounts.some((a) => a.id === cur) ? cur : r.accounts[0]?.id ?? 0))
  }, (e) => setError(e.message)), [])
  useEffect(() => { loadList() }, [loadList])

  const loadView = useCallback(() => {
    const task = viewRequest.start()
    if (!selected) { setView(null); return }
    setError('')
    api.simAccount(selected, task.signal).then((view) => {
      if (task.current()) setView(view)
    }, (e: Error) => {
      if (task.current()) { setView(null); setError(e.message) }
    })
  }, [selected, viewRequest])
  useEffect(() => {
    loadView()
    return viewRequest.cancel
  }, [loadView, viewRequest])

  const remove = async () => {
    if (!view) return
    const ok = await confirm({
      title: '删除模拟账户',
      message: `删除模拟账户「${view.account.name}」及其全部委托记录？不可恢复。`,
      confirmText: '删除账户',
      danger: true,
    })
    if (!ok) return
    try {
      await api.deleteSimAccount(view.account.id)
      toast.success(`已删除模拟账户「${view.account.name}」`)
      await loadList()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }

  const createQuickDefault = async () => {
    if (!defaults) return
    setError('')
    try {
      const r = await api.createSimAccount({ name: '默认跟单模拟盘', cash: 1000000, start: '', params: defaults })
      toast.success('已创建 100 万元默认模拟账户')
      await loadList()
      setSelected(r.id)
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>模拟交易与跟单调仓</h1>
          <p className="sub">
            支持按「投资组合 × 今日大盘温度计仓位」一键测算应买应卖股数并批量挂单。委托在下一交易日按本地收盘价撮合，每笔交割均可追溯。
          </p>
        </div>
        <div className="actions">
          {accounts.length > 0 && <button className="btn btn-primary" disabled={creating} onClick={() => setCreating(true)}>
            <Plus className="h-4 w-4" />
            新建自定义账户
          </button>}
        </div>
      </div>
      {error && <div className="error" role="alert" onClick={() => setError('')}>{error}</div>}

      {accounts.length === 0 && defaults ? <section className="panel flex min-h-[320px] flex-col items-center justify-center gap-4 p-8 text-center">
        <Wallet className="h-10 w-10 text-[var(--accent)]" />
        <div><h2 className="m-0 text-lg">开始你的模拟盘</h2><p className="muted m-0 mt-2 text-sm">用本地行情按下一交易日收盘撮合，检查策略仓位、风控和调仓计划。</p></div>
        <button type="button" className="btn btn-primary" onClick={createQuickDefault}>一键开启 100 万模拟盘</button>
      </section> : <div className="pf-layout">
        <aside className="panel pf-list">
          {accounts.length === 0 && (
            <div className="empty space-y-3 py-6">
              <div>还没有模拟账户</div>
              {defaults && (
                <button type="button" className="btn btn-primary text-xs" onClick={createQuickDefault}>
                  一键开启 100 万模拟盘
                </button>
              )}
            </div>
          )}
          {accounts.map((a) => (
            <button key={a.id} className={`pf-item ${a.id === selected ? 'on' : ''}`} onClick={() => { setCreating(false); setSelected(a.id) }}>
              <strong>{a.name}</strong>
              <span className="muted small">初始 {money(a.cash)} · {a.start} 起</span>
            </button>
          ))}
        </aside>
        <div className="pf-main">
          {creating && defaults ? (
            <CreateForm defaults={defaults} onCancel={() => setCreating(false)} onCreated={(id) => { setCreating(false); loadList().then(() => setSelected(id)) }} />
          ) : view ? (
            <Account view={view} reload={loadView} onDelete={remove} onError={setError} />
          ) : null}
        </div>
      </div>}
    </div>
  )
}

function CreateForm({ defaults, onCancel, onCreated }: { defaults: SimParams; onCancel: () => void; onCreated: (id: number) => void }) {
  const [name, setName] = useState('')
  const [cash, setCash] = useState(1000000)
  const [start, setStart] = useState('')
  const [p, setP] = useState<SimParams>(defaults)
  const [error, setError] = useState('')
  const num = (k: Exclude<keyof SimParams, 'checkPriceLimit'>, label: string, step: number, scale = 1, help = '') => (
    <label className="field">
      <span>{label}</span>
      <input type="number" step={step} value={+(((p[k] as number) ?? 0) * scale).toFixed(6)} onChange={(e) => setP({ ...p, [k]: (e.target.valueAsNumber || 0) / scale })} />
      {help && <small className="muted">{help}</small>}
    </label>
  )
  const create = async () => {
    setError('')
    try {
      const r = await api.createSimAccount({ name, cash, start, params: p })
      onCreated(r.id)
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }
  return (
    <section className="panel pf-editor">
      <div className="panel-head"><strong>新建模拟账户</strong><span className="muted">参数创建后不可修改（改参数会让历史成交失去依据）</span></div>
      <div className="form-grid">
        <label className="field"><span>名称</span><input value={name} maxLength={40} onChange={(e) => setName(e.target.value)} /></label>
        <label className="field"><span>初始资金（元）</span><input type="number" step={10000} value={cash} onChange={(e) => setCash(e.target.valueAsNumber || 0)} /></label>
        <label className="field"><span>起始日（可空）</span><input type="date" value={start} onChange={(e) => setStart(e.target.value)} /><small className="muted">空为今天；净值曲线从这天开始</small></label>
        {num('commissionRate', '佣金费率（万分之）', 0.1, 10000)}
        {num('minCommission', '最低佣金（元）', 1)}
        {num('stampDuty', '印花税（万分之，股票卖出）', 0.5, 10000)}
        {num('slippageBps', '滑点（基点）', 1, 1, '买入价上浮、卖出价下浮')}
        {num('lotSize', '每手股数', 100)}
        {num('expireDays', '委托有效期（交易日）', 1, 1, '停牌等原因超过这么多交易日未成交则过期')}
        {num('maxOrderAmount', '单笔金额上限（元，0 不限）', 10000, 1, '风控：超过则拒绝提交')}
        <label className="field">
          <span>涨跌停撮合约束</span>
          <label className="flex items-center gap-2 text-xs text-[var(--ink)] pt-1.5">
            <input type="checkbox" checked={!!p.checkPriceLimit} onChange={(e) => setP({ ...p, checkPriceLimit: e.target.checked })} />
            启用（涨停不买、跌停不卖，顺延至次日）
          </label>
          <small className="muted">主板按 ±9.8%，创业板/科创板按 ±19.8% 判定</small>
        </label>
      </div>
      {error && <div className="error" style={{ margin: '0 16px 12px' }}>{error}</div>}
      <div className="form-foot" style={{ padding: '0 16px 16px' }}>
        <span style={{ flex: 1 }} />
        <button className="btn" onClick={onCancel}>取消</button>
        <button className="btn btn-primary" disabled={!name.trim()} onClick={create}>创建</button>
      </div>
    </section>
  )
}

function Account({ view, reload, onDelete, onError }: { view: SimView; reload: () => void; onDelete: () => void; onError: (s: string) => void }) {
  const { account: a, state: s } = view
  const { theme } = useTheme()
  const ret = s.equity / a.cash - 1
  const curve = useMemo(() => s.curve ?? [], [s.curve])
  const bench = useMemo(() => view.bench ?? [], [view.bench])
  const benchRet = curve.length > 1 && bench[0] > 0 ? bench[bench.length - 1] / bench[0] - 1 : null
  const name = (code: string) => view.names[code] ?? ''

  const option = useMemo<EChartsOption | null>(() => {
    if (curve.length < 2) return null
    const ink = cssVar('--ink-2'), inkMain = cssVar('--ink'), line = cssVar('--chart-grid') || cssVar('--line')
    return {
      animation: false,
      tooltip: {
        trigger: 'axis',
        backgroundColor: cssVar('--tooltip-bg') || cssVar('--panel'),
        borderColor: cssVar('--tooltip-border') || cssVar('--line-strong'),
        borderWidth: 1,
        textStyle: { color: inkMain, fontSize: 12 },
        valueFormatter: (v: unknown) => (typeof v === 'number' ? fmtNumber(v,4) : String(v)),
      },
      legend: { top: 0, left: 0, textStyle: { color: ink, fontSize: 12 }, itemWidth: 14, itemHeight: 3 },
      grid: { left: 54, right: 24, top: 34, bottom: 50 },
      xAxis: { type: 'category', data: curve.map((p) => p.date), boundaryGap: false, axisLine: { lineStyle: { color: line } }, axisTick: { show: false }, axisLabel: { color: ink, fontSize: 11 } },
      yAxis: { type: 'value', scale: true, splitLine: { lineStyle: { color: line, type: 'dashed' } }, axisLabel: { color: ink, fontSize: 11 } },
      dataZoom: [{ type: 'inside' }, { type: 'slider', height: 18, bottom: 8, borderColor: cssVar('--line'), textStyle: { color: ink } }],
      series: [
        { name: '账户净值', type: 'line', data: curve.map((p) => p.equity / a.cash), showSymbol: false, lineStyle: { width: 2, color: cssVar('--accent') }, itemStyle: { color: cssVar('--accent') } },
        { name: '沪深300', type: 'line', data: bench.map((b) => (bench[0] > 0 ? b / bench[0] : null)), showSymbol: false, lineStyle: { width: 1.3, color: ink }, itemStyle: { color: ink } },
      ],
    }
  }, [curve, bench, a.cash, theme])

  const st = view.stats
  const tiles: { k: string; v: string; sub: string; cls?: string }[] = [
    { k: '总资产', v: money(s.equity), sub: `初始 ${money(a.cash)} · 可用现金 ${money(s.cash)}` },
    {
      k: '总收益 / 超额',
      v: pct(ret, 2),
      sub:
        st?.excessRet != null
          ? `超额 ${pct(st.excessRet, 2)}（沪深300 ${pct(st.benchRet ?? 0, 2)}）`
          : benchRet === null
            ? ''
            : `同期沪深300 ${pct(benchRet, 2)}`,
      cls: dir(ret),
    },
    {
      k: '年化 / 夏普',
      v: st?.cagr != null ? pct(st.cagr, 1) : '—',
      sub: st?.sharpe != null ? `夏普 ${fmtNumber(st.sharpe,2)} · 波动 ${pct(st.vol ?? 0, 1).replace('+', '')}` : `交易日 ${st?.tradingDays ?? curve.length} 天`,
      cls: st?.cagr != null ? dir(st.cagr) : '',
    },
    {
      k: '最大回撤 / 费用',
      v: st ? pct(st.maxDD, 2) : '—',
      sub: `已实现 ${money(s.realized)} · 成交 ${st?.filledOrders ?? 0} 笔 · 费 ${money(s.fees)}`,
      cls: st && st.maxDD < -0.0005 ? 'down' : '',
    },
  ]
  return (
    <>
      <section className="panel">
        <div className="panel-head">
          <strong>{a.name}</strong>
          <span className="muted text-xs">
            {a.start} 起 · 回放到 {s.asOf || '—'}（撮合 {view.cutoff} 前日线）· 佣金万 {fmtNumber(a.params.commissionRate * 1e4,1)}、最低 {a.params.minCommission} 元、
            印花税万 {fmtNumber(a.params.stampDuty * 1e4,1)}、滑点 {a.params.slippageBps} bp
            {a.params.maxOrderAmount > 0 && `、单笔上限 ${money(a.params.maxOrderAmount)}`}
            {a.params.checkPriceLimit && '、启用涨跌停约束'}
          </span>
          <span style={{ flex: 1 }} />
          <button className="btn btn-ghost" onClick={reload}>
            <RefreshCw className="h-3.5 w-3.5" />
            刷新
          </button>
          <button className="btn btn-ghost text-[var(--bad)]" onClick={onDelete}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </button>
        </div>
      </section>
      <div className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        {tiles.map((t) => (
          <div key={t.k} className="panel p-4">
            <div className="text-xs text-[var(--ink-2)]">{t.k}</div>
            <div className={`mt-1 text-2xl font-bold tracking-tight mono ${t.cls ?? ''}`}>{t.v}</div>
            <div className="mt-1 text-xs text-[var(--ink-3)]">{t.sub}</div>
          </div>
        ))}
      </div>
      {option && (
        <section className="panel chart-panel">
          <div className="panel-head"><strong>净值</strong><span className="muted">账户总资产 ÷ 初始资金，沪深300 为价格指数</span></div>
          <EChart option={option} height={300} />
        </section>
      )}
      <section className="panel">
        <div className="panel-head"><strong>持仓</strong><span className="muted">分红送转按除权乘数折算为持股数（相当于红利再投资）</span></div>
        {s.positions && s.positions.length > 0 ? (
          <div className="table-scroll"><table className="table static">
            <thead><tr><th>证券</th><th className="num">数量</th><th className="num">成本</th><th className="num">最新价</th><th className="num">市值</th><th className="num">浮动盈亏</th><th className="num">占比</th></tr></thead>
            <tbody>
              {s.positions.map((p) => (
                <tr key={p.code}>
                  <td><a className="mono" href={`#/quote/${p.kind}/${p.code}`}>{p.code}</a> {name(p.code)}</td>
                  <td className="num mono">{qtyText(p.qty)}</td>
                  <td className="num mono">{money(p.cost)}</td>
                  <td className="num mono">{fmtNumber(p.price,3)} <span className="muted small">{p.priceDate.slice(5)}</span></td>
                  <td className="num mono">{money(p.value)}</td>
                  <td className={`num mono ${dir(p.pnl)}`}>{money(p.pnl)}</td>
                  <td className="num mono">{fmtNumber((p.value / s.equity) * 100,1)}%</td>
                </tr>
              ))}
            </tbody>
          </table></div>
        ) : <div className="empty">空仓。</div>}
      </section>
      <SimAttributionPanel view={view} />
      <SimJournalPanel key={a.id} accountId={a.id} orders={view.orders} />
      <SimFollowPanel key={a.id} view={view} reload={reload} />
      <OrderForm accountId={a.id} onPlaced={reload} onError={onError} />
      <RebalanceForm accountId={a.id} onPlaced={reload} />
      <Orders key={a.id} orders={view.orders ?? []} name={name} accountId={a.id} onChanged={reload} onError={onError} />
    </>
  )
}

function parseSimQuery() {
  const idx = location.hash.indexOf('?')
  if (idx < 0) return { code: '', name: '', action: '' }
  const sp = new URLSearchParams(location.hash.slice(idx + 1))
  return { code: sp.get('code') ?? '', name: sp.get('name') ?? '', action: sp.get('action') ?? '' }
}

function OrderForm({ accountId, onPlaced, onError }: { accountId: number; onPlaced: () => void; onError: (s: string) => void }) {
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<SecurityHit[]>([])
  const [open, setOpen] = useState(false)
  const [code, setCode] = useState(() => parseSimQuery().code)
  const [selectedName, setSelectedName] = useState(() => parseSimQuery().name)
  const [side, setSide] = useState<'buy' | 'sell'>('buy')
  const [qty, setQty] = useState(100)
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const boxRef = useRef<HTMLDivElement>(null)
  const secRef = useRef<HTMLElement>(null)

  useEffect(() => {
    const syncQuery = () => {
      const parsed = parseSimQuery()
      if (parsed.code) {
        setCode(parsed.code)
        setSelectedName(parsed.name)
        setTimeout(() => secRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 120)
      }
    }
    syncQuery()
    window.addEventListener('hashchange', syncQuery)
    return () => window.removeEventListener('hashchange', syncQuery)
  }, [])

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onClick)
    return () => document.removeEventListener('mousedown', onClick)
  }, [])

  useEffect(() => {
    if (!q.trim()) { setHits([]); setOpen(false); return }
    const t = setTimeout(() => api.searchSecurities(q).then((r) => { setHits(r.items.filter((h) => h.kind !== 'ofund')); setOpen(true) }, () => {}), 220)
    return () => clearTimeout(t)
  }, [q])
  const submit = async () => {
    setBusy(true)
    try {
      await api.placeSimOrders(accountId, 'manual', [{ code, side, qty, note }])
      setNote('')
      onPlaced()
    } catch (e) {
      onError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section ref={secRef} className="panel">
      <div className="panel-head">
        <strong>手工下单</strong>
        {code && (
          <span className="tag tag-cold mono">
            已选 {code} {selectedName}
          </span>
        )}
        <span className="muted">按最新收盘价做风控检查；在下一个交易日收盘成交</span>
      </div>
      <div className="sim-order">
        <div ref={boxRef} className="relative min-w-60 flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--ink-3)]" />
          <input
            placeholder={code ? `已选 ${code}${selectedName ? ' ' + selectedName : ''}，可重新搜索` : '搜索股票或场内基金…'}
            value={q}
            onFocus={() => hits.length > 0 && setOpen(true)}
            onChange={(e) => setQ(e.target.value)}
            className="h-8.5 w-full rounded-lg border border-[var(--line-strong)] bg-[var(--bg-subtle)] pr-8 pl-9 text-sm text-[var(--ink)] placeholder:text-[var(--ink-3)] focus:border-[var(--accent)] focus:ring-2 focus:ring-[var(--accent-soft)] focus:outline-none"
          />
          {q && (
            <button type="button" onClick={() => { setQ(''); setHits([]); setOpen(false) }} className="absolute top-1/2 right-2.5 -translate-y-1/2 text-[var(--ink-3)] hover:text-[var(--ink)]">
              <X className="h-3.5 w-3.5" />
            </button>
          )}
          {open && hits.length > 0 && (
            <ul className="absolute top-full right-0 left-0 z-30 mt-1.5 max-h-64 list-none overflow-y-auto rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-1.5 shadow-[var(--shadow-md)]">
              {hits.map((h) => (
                <li key={h.kind + h.code}>
                  <button
                    type="button"
                    onClick={() => { setCode(h.code); setSelectedName(h.name || ''); setQ(''); setHits([]); setOpen(false) }}
                    className="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-sm text-[var(--ink)] hover:bg-[var(--panel-2)]"
                  >
                    <span><span className="mono font-semibold text-[var(--accent)]">{h.code}</span> {h.name || '（无名称）'}</span>
                    {!h.hasData && <span className="tag tag-warn">本地无数据</span>}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
        <div className="seg">
          <button className={side === 'buy' ? 'on' : ''} onClick={() => setSide('buy')}>买入</button>
          <button className={side === 'sell' ? 'on' : ''} onClick={() => setSide('sell')}>卖出</button>
        </div>
        <input className="pf-weight" type="number" step={100} min={0} value={qty} onChange={(e) => setQty(e.target.valueAsNumber || 0)} />
        <input className="sim-note" placeholder="备注（可空）" value={note} maxLength={200} onChange={(e) => setNote(e.target.value)} />
        <button className="btn btn-primary" disabled={busy || !code || qty <= 0} onClick={submit}>提交委托</button>
      </div>
    </section>
  )
}

const ETF_PROXIES = [
  { code: '510300', label: '沪深300ETF' },
  { code: '510500', label: '中证500ETF' },
  { code: '515080', label: '中证红利ETF' },
  { code: '159915', label: '创业板ETF' },
]

function RebalanceForm({ accountId, onPlaced }: { accountId: number; onPlaced: () => void }) {
  const [portfolios, setPortfolios] = useState<PortfolioData[]>([])
  const [mode, setMode] = useState<'thermo_pf' | 'strategy' | 'portfolio'>('thermo_pf')
  const [pid, setPid] = useState(0)
  const [proxy, setProxy] = useState('510300')
  const [plan, setPlan] = useState<SimPlan | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const rebRef = useRef<HTMLElement>(null)
  const toast = useToast()

  useEffect(() => {
    api.portfolios().then(
      (l) => {
        setPortfolios(l)
        setPid((cur) => cur || l[0]?.id || 0)
        if (l.length === 0) setMode('strategy')
      },
      () => setMode('strategy'),
    )
  }, [])

  useEffect(() => {
    const q = parseSimQuery()
    if (q.action === 'rebalance') {
      setTimeout(() => rebRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 150)
    }
  }, [accountId])

  const preview = async () => {
    setError('')
    setPlan(null)
    try {
      const body =
        mode === 'strategy'
          ? { strategyCode: proxy }
          : { portfolioId: pid, useThermometer: mode === 'thermo_pf' }
      setPlan(await api.planSimRebalance(accountId, body))
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }
  const confirmPlan = async () => {
    if (!plan) return
    setBusy(true)
    setError('')
    try {
      await api.placeSimOrders(
        accountId,
        mode === 'portfolio' ? 'rebalance' : 'strategy',
        (plan.plan.orders ?? []).map((o) => ({ code: o.code, side: o.side, qty: o.qty, note: `${plan.plan.note}：${o.note ?? ''}` })),
      )
      toast.success(`已批量提交 ${(plan.plan.orders ?? []).length} 笔调仓委托`)
      setPlan(null)
      onPlaced()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  const sp = plan?.strategy
  const planOrders = plan?.plan.orders ?? []
  return (
    <section ref={rebRef} className="panel">
      <div className="panel-head">
        <strong>智能跟单调仓助手</strong>
        <span className="muted">结合今日大盘温度参考仓位与最新收盘价，自动算出每只标的应买/应卖整手股数（预览确认后才下单）</span>
      </div>
      <div className="sim-order flex-wrap">
        <div className="seg sim-rebalance-modes">
          <button className={mode === 'thermo_pf' ? 'on' : ''} onClick={() => { setMode('thermo_pf'); setPlan(null) }}>
            组合 × 温度仓位（推荐）
          </button>
          <button className={mode === 'strategy' ? 'on' : ''} onClick={() => { setMode('strategy'); setPlan(null) }}>
            单只宽基 ETF 跟单
          </button>
          <button className={mode === 'portfolio' ? 'on' : ''} onClick={() => { setMode('portfolio'); setPlan(null) }}>
            组合满仓再平衡
          </button>
        </div>
        {mode !== 'strategy' ? (
          portfolios.length > 0 ? (
            <select className="sim-select" value={pid} onChange={(e) => setPid(+e.target.value)}>
              {portfolios.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}（{p.items.length} 只标的）
                </option>
              ))}
            </select>
          ) : (
            <a href="#/portfolio" className="btn btn-ghost text-xs no-underline">
              还没有投资组合，去创建一个（或切到单只 ETF 跟单）→
            </a>
          )
        ) : (
          <div className="flex flex-wrap items-center gap-1.5">
            {ETF_PROXIES.map((etf) => (
              <button
                key={etf.code}
                type="button"
                onClick={() => { setProxy(etf.code); setPlan(null) }}
                className={`cursor-pointer rounded-full border px-2.5 py-1 text-xs transition-colors ${
                  proxy === etf.code
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                    : 'border-[var(--line-strong)] bg-[var(--bg-subtle)] text-[var(--ink-2)] hover:text-[var(--ink)]'
                }`}
              >
                {etf.code} {etf.label}
              </button>
            ))}
            <input
              className="pf-weight mono text-xs"
              placeholder="6位代码"
              value={proxy}
              maxLength={6}
              onChange={(e) => setProxy(e.target.value.trim())}
            />
          </div>
        )}
        <button className="btn btn-primary" disabled={mode !== 'strategy' ? !pid : !/^\d{6}$/.test(proxy)} onClick={preview}>
          测算调仓清单
        </button>
      </div>
      {error && <div className="error" style={{ margin: '0 16px 12px' }}>{error}</div>}
      {sp && (
        <div className="mx-4 mb-3 rounded-xl border border-[var(--line)] bg-[var(--bg-subtle)] px-3.5 py-2.5 text-xs text-[var(--ink-2)]">
          大盘温度模型参考仓位（{sp.date}）：估值档 <strong className="text-[var(--ink)]">{TIER_TEXT[sp.tier] ?? '—'}</strong> 底仓{' '}
          <strong className="mono text-[var(--ink)]">{fmtNumber(sp.base * 100,0)}%</strong>
          {sp.overlay !== 0 && `，温度信号调节 ${sp.overlay > 0 ? '+' : ''}${fmtNumber(sp.overlay * 100,0)}%`} → 目标总仓位{' '}
          <strong className="mono text-[var(--accent)]">{fmtNumber(sp.weight * 100,0)}%</strong>（保留现金 {fmtNumber(100 - sp.weight * 100,0)}%）。
        </div>
      )}
      {plan && (planOrders.length === 0 ? (
        <div className="empty">当前持仓已接近目标仓位，无需调仓操作。</div>
      ) : (
        <>
          <div className="table-scroll"><table className="table static">
            <thead><tr><th>方向</th><th>证券代码 / 名称</th><th className="num">委托数量（股/份）</th><th>调仓说明</th></tr></thead>
            <tbody>
              {planOrders.map((o, i) => (
                <tr key={i}>
                  <td>
                    <span className={`tag ${o.side === 'buy' ? 'tag-hot' : 'tag-ok'}`}>{o.side === 'buy' ? '买入' : '卖出'}</span>
                  </td>
                  <td>
                    <span className="mono font-medium text-[var(--accent)]">{o.code}</span>{' '}
                    <span className="text-[var(--ink)]">{plan.names?.[o.code] ?? ''}</span>
                  </td>
                  <td className="num mono font-semibold">{qtyText(o.qty)}</td>
                  <td className="muted small">{o.note}</td>
                </tr>
              ))}
            </tbody>
          </table></div>
          <div className="form-foot" style={{ padding: '8px 16px 16px' }}>
            <span className="muted small">{plan.plan.note}</span>
            <span style={{ flex: 1 }} />
            <button className="btn" onClick={() => setPlan(null)}>取消</button>
            <button className="btn btn-primary" disabled={busy} onClick={confirmPlan}>一键提交 {planOrders.length} 笔调仓委托</button>
          </div>
        </>
      ))}
    </section>
  )
}

function Orders({ orders, name, accountId, onChanged, onError }: { orders: SimOrder[]; name: (c: string) => string; accountId: number; onChanged: () => void; onError: (s: string) => void }) {
  const [reviewId, setReviewId] = useState<number>()
  const list = [...(orders ?? [])].reverse()
  const cancel = async (o: SimOrder) => {
    try {
      await api.cancelSimOrder(accountId, o.id)
      onChanged()
    } catch (e) {
      onError(e instanceof ApiError ? e.message : String(e))
    }
  }
  const columns: DataColumn<SimOrder>[] = [
    { key: 'id', label: '#', render: (o) => <span className="mono muted">{o.id}</span>, sortValue: (o) => o.id },
    { key: 'placed', label: '提交', render: (o) => <span className="mono nowrap">{o.placedDate}</span>, sortValue: (o) => o.placedDate },
    { key: 'security', label: '证券', render: (o) => <><span className="mono">{o.code}</span> {name(o.code)}</> },
    { key: 'side', label: '方向', render: (o) => <span className={o.side === 'buy' ? 'up' : 'down'}>{o.side === 'buy' ? '买入' : '卖出'}</span> },
    { key: 'qty', label: '数量', render: (o) => qtyText(o.qty), sortValue: (o) => o.qty, className: 'num mono' },
    { key: 'status', label: '状态', render: (o) => { const [label, cls] = STATUS[o.status] ?? [o.status, 'tag-muted']; return <><span className={`tag ${cls}`}>{label}</span>{o.reason && <div className="muted small">{o.reason}</div>}</> } },
    { key: 'fillDate', label: '成交', render: (o) => o.fillDate || '—' },
    { key: 'price', label: '成交价', render: (o) => o.status === 'filled' ? fmtNumber(o.fillPrice ?? 0, 3) : '—', sortValue: (o) => o.fillPrice, className: 'num mono' },
    { key: 'amount', label: '金额', render: (o) => o.status === 'filled' ? money(o.amount ?? 0) : '—', sortValue: (o) => o.amount, className: 'num mono' },
    { key: 'fee', label: '费用', render: (o) => o.status === 'filled' ? money(o.fee ?? 0) : '—', sortValue: (o) => o.fee, className: 'num mono' },
    { key: 'source', label: '来源 / 说明', render: (o) => <><span className="muted">{SOURCE[o.source] ?? o.source}</span>{o.note && <div className="muted">{o.note}</div>}</> },
    { key: 'actions', label: '操作 / 复盘', render: (o) => <div onClick={(e) => e.stopPropagation()}>{o.status === 'pending' && <button className="btn btn-ghost" onClick={() => cancel(o)}>撤单</button>}{o.status === 'filled' && (reviewId === o.id ? <SimReview accountId={accountId} order={o} onClose={() => setReviewId(undefined)} onSaved={onChanged} /> : <><button className="btn btn-ghost" onClick={() => setReviewId(o.id)}>复盘</button>{o.reviewTags && <div className="small">{o.reviewTags.replaceAll(',', ' · ')}</div>}{o.reviewNote && <div className="muted small whitespace-pre-wrap break-words max-w-60">{o.reviewNote}</div>}</>)}</div> },
  ]
  return (
    <section className="panel">
      <div className="panel-head"><strong>委托</strong><span className="muted">{orders.length} 笔；委托只新增、不删除</span></div>
      {list.length === 0 ? <div className="empty">还没有委托。</div> : (<>
        <DataTable rows={list} columns={columns} rowKey={(o) => o.id} storageKey="sim-orders" />
        <div className="hidden table-scroll scroll-y">
          <table className="table static sim-orders">
            <thead><tr><th>#</th><th>提交</th><th>证券</th><th>方向</th><th className="num">数量</th><th>状态</th><th>成交</th><th className="num">成交价</th><th className="num">金额</th><th className="num">费用</th><th>来源 / 说明</th><th>操作 / 复盘</th></tr></thead>
            <tbody>
              {list.map((o) => {
                const [label, cls] = STATUS[o.status] ?? [o.status, 'tag-muted']
                return (
                  <tr key={o.id}>
                    <td className="mono muted">{o.id}</td>
                    <td className="mono nowrap">{o.placedDate}</td>
                    <td className="nowrap"><span className="mono">{o.code}</span> {name(o.code)}</td>
                    <td className={o.side === 'buy' ? 'up' : 'down'}>{o.side === 'buy' ? '买入' : '卖出'}</td>
                    <td className="num mono">{qtyText(o.qty)}</td>
                    <td><span className={`tag ${cls}`}>{label}</span>{o.reason && <div className="muted small">{o.reason}</div>}</td>
                    <td className="mono nowrap">{o.fillDate || '—'}</td>
                    <td className="num mono">{o.status === 'filled' ? fmtNumber(o.fillPrice ?? 0,3) : '—'}</td>
                    <td className="num mono">{o.status === 'filled' ? money(o.amount ?? 0) : '—'}</td>
                    <td className="num mono">{o.status === 'filled' ? money(o.fee ?? 0) : '—'}</td>
                    <td className="small"><span className="muted">{SOURCE[o.source] ?? o.source}</span>{o.note && <div className="muted">{o.note}</div>}</td>
                    <td>
                      {o.status === 'pending' && <button className="btn btn-ghost" onClick={() => cancel(o)}>撤单</button>}
                      {o.status === 'filled' && (reviewId === o.id
                        ? <SimReview accountId={accountId} order={o} onClose={() => setReviewId(undefined)} onSaved={onChanged} />
                        : <><button className="btn btn-ghost" onClick={() => setReviewId(o.id)}>复盘</button>
                          {o.reviewTags && <div className="small">{o.reviewTags.replaceAll(',', ' · ')}</div>}
                          {o.reviewNote && <div className="muted small whitespace-pre-wrap break-words max-w-60">{o.reviewNote}</div>}</>)}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div></>)}
    </section>
  )
}
