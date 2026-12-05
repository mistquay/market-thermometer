import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { Bell, BellPlus, X } from 'lucide-react'
import { api, type AlertMetric, type AlertTarget, type AlertWatchStatus, type CompositeAlert, type CompositeCondition, type CompositeMetric, type PriceAlert, type PriceAlertInput, type PriceAlertLog } from './api'
import { useLiveStream } from './hooks/useLiveStream'
import { useToast } from './ui/Feedback'
import { ErrorBoundary } from './ui/ErrorBoundary'

const metrics: Record<AlertMetric, string> = { price: '价格', change_pct: '涨跌幅 (%)', pe_pct: '近 5 年 PE 分位 (%)', rsi14: 'RSI(14)' }
const kinds = { stock: 'A 股', fund: '场内 ETF', crypto: '加密交易对' }
const formatTime = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'short' })
const inputClass = 'rounded-md border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2.5 py-1.5 text-sm text-[var(--ink)]'
const compositeMetrics: Partial<Record<CompositeMetric, string>> = { price: '价格', change_pct: '涨跌幅 (%)', ma20: 'MA20', rsi14: 'RSI(14)', valuation_pct: '估值分位 (%)', factor_rank: '综合因子排名 (%)', thermo_tier: '温度计档位（1便宜 / 2合理 / 3昂贵）' }
const compositeKinds = { stock: 'A 股', fund: '场内 ETF', crypto: '加密交易对', index: '指数' } as const
const closeCompositeMetrics = new Set<CompositeMetric>(['ma20', 'rsi14', 'valuation_pct', 'thermo_tier', 'factor_rank'])
const compositeMetricOptions = (condition: CompositeCondition) => Object.entries(compositeMetrics).filter(([value]) => {
  if (value === 'factor_rank' && condition.kind !== 'stock') return value === condition.metric
  if (condition.kind === 'crypto' && closeCompositeMetrics.has(value as CompositeMetric)) return value === condition.metric
  if (condition.kind === 'index' && closeCompositeMetrics.has(value as CompositeMetric) && value !== 'thermo_tier') return value === condition.metric
  return true
})
function CompositeAlertPanel() {
  const toast = useToast()
  const [items, setItems] = useState<CompositeAlert[]>([])
  const [editing, setEditing] = useState<CompositeAlert | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const blank = (): CompositeCondition => ({ kind: 'stock', code: '', metric: 'price', op: 'gte', threshold: 0 })
  const [name, setName] = useState('')
  const [logic, setLogic] = useState<'and' | 'or'>('and')
  const [conditions, setConditions] = useState<CompositeCondition[]>([blank(), blank()])
  const [cooldownMin, setCooldownMin] = useState(60)
  useEffect(() => { api.compositeAlerts().then(setItems, (e: Error) => setError(e.message)) }, [])
  const start = (item?: CompositeAlert) => {
    setEditing(item ?? null); setFormOpen(true); setName(item?.name ?? ''); setLogic(item?.logic ?? 'and'); setConditions(item?.conditions?.length ? item.conditions : [blank(), blank()]); setCooldownMin(item?.cooldownMin ?? 60); setError('')
  }
  const save = async () => {
    setBusy(true); setError('')
    try {
      const saved = await api.saveCompositeAlert({ name, logic, conditions, enabled: editing?.enabled ?? true, cooldownMin, muteStart: editing?.muteStart ?? '', muteEnd: editing?.muteEnd ?? '' }, editing?.id)
      setItems((all) => editing ? all.map((item) => item.id === saved.id ? saved : item) : [saved, ...all]); setEditing(null); setFormOpen(false); toast.success('复合告警已保存')
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const remove = async (id: number) => {
    setBusy(true)
    try { await api.deleteCompositeAlert(id); setItems((all) => all.filter((item) => item.id !== id)) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  return <div className="grid gap-3">
    {error && <div className="error" role="alert">{error}</div>}
    {formOpen ? <div className="grid gap-3 rounded-lg border border-[var(--line)] p-3 text-sm">
      <div className="grid gap-3 sm:grid-cols-3"><label className="grid gap-1">名称<input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} maxLength={80} /></label><label className="grid gap-1">逻辑<select className={inputClass} value={logic} onChange={(e) => setLogic(e.target.value as 'and' | 'or')}><option value="and">全部满足（AND）</option><option value="or">任一满足（OR）</option></select></label><label className="grid gap-1">冷却（分钟）<input className={inputClass} type="number" min={1} max={10080} value={cooldownMin} onChange={(e) => setCooldownMin(Number(e.target.value) || 0)} /></label></div>
      <div className="grid gap-2">{conditions.map((condition, index) => <div key={index} className="grid gap-2 rounded border border-[var(--line)] p-2 sm:grid-cols-[7rem_7rem_8rem_7rem_6rem_auto]"><select className={inputClass} value={condition.kind} onChange={(e) => setConditions((all) => all.map((item, i) => { if (i !== index) return item; const kind = e.target.value as CompositeCondition['kind']; return { ...item, kind, metric: kind === 'stock' || item.metric !== 'factor_rank' ? item.metric : 'price' } }))}>{Object.entries(compositeKinds).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select><input className={inputClass} placeholder="代码" value={condition.code} onChange={(e) => setConditions((all) => all.map((item, i) => i === index ? { ...item, code: e.target.value } : item))} /><select className={inputClass} value={condition.metric} onChange={(e) => setConditions((all) => all.map((item, i) => i === index ? { ...item, metric: e.target.value as CompositeMetric } : item))}>{compositeMetricOptions(condition).map(([value, label]) => <option key={value} value={value}>{label}{value === 'factor_rank' && condition.kind !== 'stock' ? '（不适用于此标的）' : ''}</option>)}</select><select className={inputClass} value={condition.op} onChange={(e) => setConditions((all) => all.map((item, i) => i === index ? { ...item, op: e.target.value as CompositeCondition['op'] } : item))}><option value="gte">≥</option><option value="lte">≤</option><option value="gt">&gt;</option><option value="lt">&lt;</option><option value="cross_up">上穿</option><option value="cross_down">下穿</option></select><input className={inputClass} type="number" step="any" value={condition.threshold} onChange={(e) => setConditions((all) => all.map((item, i) => i === index ? { ...item, threshold: Number(e.target.value) } : item))} /><button type="button" className="btn btn-ghost" disabled={conditions.length <= 2} onClick={() => setConditions((all) => all.filter((_, i) => i !== index))}>删除</button></div>)}</div>
      {conditions.some((condition) => closeCompositeMetrics.has(condition.metric)) && <p className="muted m-0 text-xs">收盘评估：均线、RSI、估值、温度计档位和因子排名在交易日收盘同步后计算。</p>}
      <div className="flex flex-wrap justify-between gap-2"><button type="button" className="btn btn-ghost" onClick={() => setConditions((all) => all.length < 8 ? [...all, blank()] : all)}>添加条件</button><div className="flex gap-2"><button type="button" className="btn" onClick={() => { setEditing(null); setFormOpen(false) }}>取消</button><button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>{busy ? '保存中…' : '保存复合告警'}</button></div></div>
    </div> : <button type="button" className="btn btn-primary self-start" onClick={() => start()}>新建复合告警</button>}
    {items.length === 0 ? <p className="muted text-sm">还没有复合告警。</p> : <ul className="m-0 grid list-none divide-y divide-[var(--line)] p-0">{items.map((item) => <li key={item.id} className="flex flex-wrap items-center justify-between gap-2 py-3 text-sm"><div><strong>{item.name}</strong><div className="muted text-xs">{item.logic.toUpperCase()} · {item.conditions.length} 个条件 · 冷却 {item.cooldownMin} 分钟</div>{item.conditions.some((condition) => closeCompositeMetrics.has(condition.metric)) && <span className="tag tag-muted mt-1">收盘评估</span>}{item.dailyNote && <div className="muted text-xs">{item.dailyNote}</div>}{item.conditions.some((condition) => condition.metric === 'factor_rank') && <div className="muted text-xs">无当日截面排名时不触发</div>}{item.conditions.filter((condition) => condition.metric === 'factor_rank' && condition.kind !== 'stock').map((condition, conditionIndex) => <div className="muted text-xs" key={`${condition.code}-${conditionIndex}`}>综合因子排名条件不适用于此标的</div>)}</div><div className="flex gap-2"><button type="button" className="btn btn-ghost" onClick={() => start(item)}>编辑</button><button type="button" className="btn btn-ghost" disabled={busy} onClick={() => void remove(item.id)}>删除</button></div></li>)}</ul>}
  </div>
}

function AlertDialog({ target, onClose, recent, watchStatuses = [], startWithForm = false }: { target?: AlertTarget; onClose: () => void; recent?: PriceAlertLog; watchStatuses?: AlertWatchStatus[]; startWithForm?: boolean }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const title = useId()
  const toast = useToast()
  const [items, setItems] = useState<PriceAlert[]>([])
  const [logs, setLogs] = useState<PriceAlertLog[]>([])
  const [section, setSection] = useState<'rules' | 'logs' | 'composite'>('rules')
  const [editing, setEditing] = useState<PriceAlert | null>(null)
  const [creating, setCreating] = useState(startWithForm)
  const [kind, setKind] = useState<AlertTarget['kind']>(target?.kind ?? 'stock')
  const [metric, setMetric] = useState<AlertMetric>('price')
  const [deleting, setDeleting] = useState<number>()
  const [busy, setBusy] = useState(false)
  const [loading, setLoading] = useState(!target)
  const [error, setError] = useState('')

  useEffect(() => { dialog.current?.showModal() }, [])
  useEffect(() => {
    if (target) return
    let active = true
    Promise.all([api.priceAlerts(), api.priceAlertLogs()]).then(([rules, history]) => {
      if (active) { setItems(rules); setLogs(history) }
    }, (e: Error) => { if (active) setError(e.message) }).finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [target])

  const startEdit = (item: PriceAlert | null) => {
    setEditing(item)
    setCreating(true)
    setKind(item?.kind ?? 'stock')
    setMetric(item?.metric ?? 'price')
    setError('')
  }
  const update = async (action: () => Promise<void>) => {
    setBusy(true)
    setError('')
    try { await action() }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const save = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const rule: PriceAlertInput = {
      kind, code: target?.code ?? String(data.get('code')), name: target?.name ?? String(data.get('name')),
      metric, op: data.get('op') === 'lte' ? 'lte' : 'gte', threshold: Number(data.get('threshold')),
      cooldownMin: Number(data.get('cooldown')), enabled: editing?.enabled ?? true, note: String(data.get('note')),
    }
    void update(async () => {
      const result = await api.savePriceAlert(rule, editing?.id)
      if (target) { toast.success('已设盯盘告警'); onClose(); return }
      setItems((all) => editing ? all.map((item) => item.id === result.id ? result : item) : [result, ...all])
      setCreating(false)
    })
  }
  const history = recent && !logs.some(({ id }) => id === recent.id) ? [recent, ...logs] : logs

  return <dialog ref={dialog} aria-labelledby={title} onCancel={onClose}
    className="m-auto max-h-[85dvh] w-[min(44rem,calc(100%-2rem))] overflow-auto rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] text-[var(--ink)] shadow-xl backdrop:bg-black/50">
    <div className="grid gap-4 p-4 sm:p-5">
      <div className="flex items-center justify-between gap-3">
        <h2 id={title} className="m-0 text-base font-semibold">{target ? `设告警 · ${target.name || target.code}` : '盯盘告警'}</h2>
        <button type="button" className="btn btn-ghost" aria-label="关闭告警窗口" onClick={onClose}><X className="h-4 w-4" /></button>
      </div>
      {error && <div className="error" role="alert">{error}</div>}
      {watchStatuses.map((status) => <div className="error" role="alert" key={status.topic}>{status.topic}：{status.message}</div>)}
      {creating ? <form onSubmit={save} key={editing?.id ?? 'new'} className="grid gap-4 text-sm">
        {!target && <div className="grid gap-3 sm:grid-cols-3">
          <label className="grid gap-1">类别<select className={inputClass} value={kind} onChange={(e) => {
            const next = e.target.value as AlertTarget['kind']
            setKind(next)
            if (next !== 'stock' && metric === 'pe_pct') setMetric('price')
          }}>{Object.entries(kinds).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>
          <label className="grid gap-1">代码<input className={inputClass} name="code" defaultValue={editing?.code} placeholder={kind === 'crypto' ? 'BTCUSDT' : kind === 'fund' ? '510300' : '600519'} maxLength={24} required /></label>
          <label className="grid gap-1">名称（可选）<input className={inputClass} name="name" defaultValue={editing?.name} maxLength={80} /></label>
        </div>}
        <div className="grid gap-3 sm:grid-cols-3">
          <label className="grid gap-1">指标<select className={inputClass} value={metric} onChange={(e) => setMetric(e.target.value as AlertMetric)}>
            {Object.entries(metrics).filter(([value]) => kind === 'stock' || value !== 'pe_pct').map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select></label>
          <label className="grid gap-1">触发方向<select className={inputClass} name="op" defaultValue={editing?.op ?? 'gte'}><option value="gte">上穿或达到</option><option value="lte">下穿或达到</option></select></label>
          <label className="grid gap-1">阈值<input className={inputClass} name="threshold" type="number" step="any" defaultValue={editing?.threshold} required /></label>
        </div>
        <div className="grid gap-3 sm:grid-cols-[10rem_1fr]">
          <label className="grid gap-1">冷却（分钟）<input className={inputClass} name="cooldown" type="number" min={1} max={10080} defaultValue={editing?.cooldownMin ?? 60} required /></label>
          <label className="grid gap-1">备注（可选）<input className={inputClass} name="note" defaultValue={editing?.note} maxLength={300} /></label>
        </div>
        <p className="muted m-0 text-xs">首次取值建立基线，穿越阈值时触发。{metric === 'pe_pct' || metric === 'rsi14' ? '收盘同步后检查。' : kind === 'crypto' ? '涨跌幅使用交易对的 24 小时变化。' : '在 A 股交易时段检查。'}</p>
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" onClick={target ? onClose : () => { setCreating(false); setError('') }}>取消</button>
          <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '保存中…' : '保存告警'}</button>
        </div>
      </form> : <>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="seg" aria-label="告警视图">
            <button type="button" className={section === 'rules' ? 'on' : ''} aria-pressed={section === 'rules'} onClick={() => setSection('rules')}>规则</button>
            <button type="button" className={section === 'logs' ? 'on' : ''} aria-pressed={section === 'logs'} onClick={() => setSection('logs')}>触发记录</button>
            <button type="button" className={section === 'composite' ? 'on' : ''} aria-pressed={section === 'composite'} onClick={() => setSection('composite')}>复合告警</button>
          </div>
          <button type="button" className="btn" disabled={loading} onClick={() => startEdit(null)}><BellPlus className="h-4 w-4" /> 新建告警</button>
        </div>
        {loading ? <p className="muted text-sm" role="status">正在读取告警…</p> : section === 'rules' ? (
          items.length === 0 ? <p className="muted text-sm">还没有盯盘告警。</p> : <ul className="m-0 grid list-none divide-y divide-[var(--line)] p-0">
            {items.map((item) => <li key={item.id} className="flex flex-wrap items-center justify-between gap-2 py-3 text-sm">
              <div className="min-w-0 break-words">
                <strong>{item.code} {item.name}</strong>
                <div className="muted text-xs">{metrics[item.metric]} {item.op === 'gte' ? '≥' : '≤'} {item.threshold} · 冷却 {item.cooldownMin} 分钟</div>
                {item.note && <div className="muted text-xs">{item.note}</div>}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <label className="flex items-center gap-1 text-xs"><input type="checkbox" checked={item.enabled} disabled={busy} onChange={() => void update(async () => {
                  const result = await api.savePriceAlert({ ...item, enabled: !item.enabled }, item.id)
                  setItems((all) => all.map((a) => a.id === result.id ? result : a))
                })} />启用</label>
                <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => startEdit(item)}>编辑</button>
                {deleting === item.id ? <>
                  <button type="button" className="btn btn-ghost" onClick={() => setDeleting(undefined)}>取消</button>
                  <button type="button" className="btn" disabled={busy} onClick={() => void update(async () => {
                    await api.deletePriceAlert(item.id)
                    setItems((all) => all.filter((a) => a.id !== item.id)); setDeleting(undefined)
                  })}>确认删除</button>
                </> : <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => setDeleting(item.id)}>删除</button>}
              </div>
            </li>)}
          </ul>
        ) : section === 'composite' ? <ErrorBoundary resetKey="composite-alerts" onClose={onClose}><CompositeAlertPanel /></ErrorBoundary> : history.length === 0 ? <p className="muted text-sm">暂无触发记录。</p> : <ul className="m-0 grid list-none divide-y divide-[var(--line)] p-0">
          {history.map((item) => <li key={item.id} className="flex flex-wrap justify-between gap-2 py-3 text-sm"><span>{item.message}</span><time className="muted text-xs" dateTime={new Date(item.triggeredAt).toISOString()}>{formatTime.format(item.triggeredAt)}</time></li>)}
        </ul>}
      </>}
    </div>
  </dialog>
}

export function SetAlertButton({ target }: { target?: AlertTarget }) {
  const [open, setOpen] = useState(false)
  return <>
    <button type="button" className="btn" onClick={() => setOpen(true)}><BellPlus className="h-3.5 w-3.5" />设告警</button>
    {open && <ErrorBoundary resetKey="alert-dialog" onClose={() => setOpen(false)}><AlertDialog target={target} startWithForm onClose={() => setOpen(false)} /></ErrorBoundary>}
  </>
}

export function AlertCenter({ createOpen, onCreateClose }: { createOpen: boolean; onCreateClose: () => void }) {
  const toast = useToast()
  const [open, setOpen] = useState(false)
  const [unread, setUnread] = useState(false)
  const [recent, setRecent] = useState<PriceAlertLog>()
  const [watchStatuses, setWatchStatuses] = useState<Record<string, AlertWatchStatus>>({})
  const watchStatusEvents = useRef(new Set<string>())
  useEffect(() => {
    let active = true
    api.alertWatchStatuses().then((items) => {
      if (!active) return
      const snapshot = Object.fromEntries(items.filter((item) => !watchStatusEvents.current.has(item.topic)).map((item) => [item.topic, item]))
      setWatchStatuses((current) => ({ ...snapshot, ...current }))
    }).catch(() => { /* SSE remains available when the snapshot cannot be read. */ })
    return () => { active = false }
  }, [])
  // P9-B1：告警流挂在全局单连接上，切页重建连接存在短暂空窗（alerts 无快照回放）。
  // 非首次（重新）连接后补拉监控状态与最近触发日志，补齐空窗内漏推的告警。
  const lastLogId = useRef(0)
  const refillAlerts = (first: boolean) => {
    if (first) {
      if (lastLogId.current === 0) api.priceAlertLogs(1).then((items) => { lastLogId.current = Math.max(lastLogId.current, items[0]?.id ?? 0) }, () => {})
      return
    }
    api.alertWatchStatuses().then((items) => setWatchStatuses(Object.fromEntries(items.map((item) => [item.topic, item]))), () => {})
    const baseline = lastLogId.current
    api.priceAlertLogs(10).then((items) => {
      const missed = items.filter((item) => item.id > baseline && item.id > lastLogId.current).sort((a, b) => a.id - b.id)
      if (missed.length === 0) return
      lastLogId.current = Math.max(lastLogId.current, ...missed.map((item) => item.id))
      setRecent(missed[missed.length - 1])
      setUnread(!open && !createOpen)
      for (const entry of missed.slice(-3)) toast.info(entry.message)
    }, () => {})
  }
  useLiveStream<{ alert_triggered: PriceAlertLog; alert_watch_paused: AlertWatchStatus; alert_watch_resumed: AlertWatchStatus }>('alerts', {
    alert_triggered: (entry) => {
      lastLogId.current = Math.max(lastLogId.current, entry.id)
      setRecent(entry)
      setUnread(!open && !createOpen)
      toast.info(entry.message)
    },
    alert_watch_paused: (status) => {
      watchStatusEvents.current.add(status.topic)
      setWatchStatuses((current) => ({ ...current, [status.topic]: status }))
      setUnread(!open && !createOpen)
      toast.error(status.message)
    },
    alert_watch_resumed: (status) => {
      watchStatusEvents.current.add(status.topic)
      setWatchStatuses((current) => {
        const next = { ...current }
        delete next[status.topic]
        return next
      })
    },
  }, async () => ({}), { onReconnect: ({ first }) => refillAlerts(first) })
  return <>
    <button type="button" className="relative flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--line-strong)] bg-[var(--panel)] text-[var(--ink-2)] hover:text-[var(--ink)]"
      aria-label={unread ? '盯盘告警，有新提醒' : '盯盘告警'} title="盯盘告警" onClick={() => { setUnread(false); setOpen(true) }}>
      <Bell className="h-4 w-4" />
      {unread && <span className="absolute top-0.5 right-0.5 h-1.5 w-1.5 rounded-full bg-[var(--bad)]" />}
    </button>
    {(open || createOpen) && <ErrorBoundary resetKey="alert-dialog" onClose={() => { setOpen(false); onCreateClose() }}><AlertDialog key={createOpen ? 'new' : 'center'} startWithForm={createOpen} recent={recent} watchStatuses={Object.values(watchStatuses)} onClose={() => { setOpen(false); onCreateClose() }} /></ErrorBoundary>}
  </>
}

