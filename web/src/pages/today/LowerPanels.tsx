import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '../../api'
import type { CalendarEvent, HomeBreadth, TdxTopBoardResp, TdxUnusualResp, Watchworthy } from '../../api/types'
import { useVisibilityPoll } from '../../hooks/useVisibilityPoll'
import { pageHref } from '../../navigationModel'
import { quoteHash } from '../../quoteTargets'
import { unusualCardState, unusualDirClass } from '../../tdxView'
import { HelpTip } from '../../ui/HelpTip'
import { SecName } from '../../ui/SecName'
import { Term } from '../../ui/Term'
import { InsufficientState, LoadingState } from '../../ui/StateViews'
import { limitConclusion, pctText, priceText, toneOf, watchTrackText } from './todayModel'

const RANKS = [
  { type: 'rise', label: '涨幅', unit: 'pct' },
  { type: 'fall', label: '跌幅', unit: 'pct' },
  { type: 'volumeRatio', label: '量比', unit: 'x' },
  { type: 'turnover', label: '换手', unit: 'pct' },
] as const

const errText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** 涨跌榜：先一句结论（涨停、跌停、炸板率），再前 8 名；全部是“名称 + 代码”。 */
export function RankPanel({ breadth, live, initial }: { breadth: HomeBreadth | undefined; live: boolean; initial?: TdxTopBoardResp }) {
  const [type, setType] = useState<(typeof RANKS)[number]['type']>('rise')
  // v4 P8：首页第三行的 bundle 已取到涨幅榜时直接用（切换榜单后照常请求）。
  const [data, setData] = useState<TdxTopBoardResp | null>(initial ?? null)
  const primed = useRef(!!initial)
  const [error, setError] = useState('')
  const load = useCallback(async () => {
    try {
      setData(await api.tdxTopBoard(type, 8))
      setError('')
    } catch (e) {
      setError(errText(e))
    }
  }, [type])
  useEffect(() => {
    if (primed.current) { primed.current = false; return }
    void load()
  }, [load])
  useVisibilityPoll(() => load(), live ? 30_000 : null, { key: type })
  const unit = RANKS.find((r) => r.type === type)?.unit
  const items = data?.available ? data.items : []
  return (
    <section className="panel" aria-label="涨跌榜" data-ux-block="rank">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold">涨跌榜</h2>
        <HelpTip helpKey="rank" label="涨跌榜" />
        <div className="ml-auto seg" role="group" aria-label="榜单">
          {RANKS.map((r) => <button key={r.type} type="button" aria-pressed={type === r.type} onClick={() => setType(r.type)}>{r.label}</button>)}
        </div>
      </div>
      {breadth && <p className="today-concl">{limitConclusion(breadth)}。</p>}
      {data && !data.available ? <p className="muted m-0 p-3 text-xs" title={data.reason}>排行暂时取不到（通达信行情没有响应），稍后自动重试。</p>
        : error && !data ? <p className="muted m-0 p-3 text-xs" role="alert">排行加载失败：{error}</p>
          : !data ? <LoadingState inline label="正在读取排行…" className="px-4 py-4" />
            : <table className="table static today-tbl">
              <thead><tr><th>名称 / 代码</th><th className="num">现价</th><th className="num">{RANKS.find((r) => r.type === type)?.label}</th></tr></thead>
              <tbody>{items.map((it) => {
                const v = unit === 'pct' ? it.value / 100 : it.value
                const tone = type === 'rise' || type === 'fall' ? toneOf(v) : 'flat'
                return (
                  <tr key={it.code}>
                    <td className="max-w-0"><SecName code={it.code} name={it.name} href={quoteHash({ kind: 'stock', code: it.code })} /></td>
                    <td className="num mono">{priceText(it.price)}</td>
                    <td className={`num mono ${tone}`}>{unit === 'pct' ? (type === 'turnover' ? `${it.value.toFixed(2)}%` : pctText(v)) : `${it.value.toFixed(2)} 倍`}</td>
                  </tr>
                )
              })}</tbody>
            </table>}
    </section>
  )
}

/** 盘中异动：白话描述，自选与持仓相关的排在前面并标“我的”；采集中写“采集中”，不把超时原文给用户看。 */
export function UnusualPanel({ live, initial }: { live: boolean; initial?: TdxUnusualResp }) {
  const [mineOnly, setMineOnly] = useState(false)
  const [data, setData] = useState<TdxUnusualResp | null>(initial ?? null)
  const primed = useRef(!!initial)
  const [error, setError] = useState('')
  const load = useCallback(async () => {
    try {
      setData(await api.tdxUnusual(8, undefined, { mineOnly }))
      setError('')
    } catch (e) {
      setError(errText(e))
    }
  }, [mineOnly])
  useEffect(() => {
    if (primed.current) { primed.current = false; return }
    void load()
  }, [load])
  useVisibilityPoll(() => load(), data?.warming ? 3_000 : live ? 20_000 : null, { key: mineOnly ? 1 : 0 })
  const state = data ? unusualCardState(data, mineOnly) : null
  const mineN = (data?.items ?? []).filter((it) => it.mine).length
  return (
    <section className="panel" aria-label="盘中异动" data-ux-block="unusual">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold"><Term k="unusualMove">盘中异动</Term></h2>
        <HelpTip helpKey="unusual" label="盘中异动" />
        <span className="muted text-xs">每 20 秒</span>
        <div className="ml-auto seg" role="group" aria-label="异动范围">
          <button type="button" aria-pressed={!mineOnly} onClick={() => setMineOnly(false)}>全部</button>
          <button type="button" aria-pressed={mineOnly} onClick={() => setMineOnly(true)}>我的</button>
        </div>
      </div>
      {state?.kind === 'ok' && <p className="today-concl">{mineN > 0 ? <><b>{mineN} 条与你有关</b>，排在前面</> : mineOnly ? '只看与你有关的异动' : '你的自选和持仓暂时没有异动，下面是全市场最新'}{state.staleNote ? `。${state.staleNote}` : '。'}</p>}
      {!data ? (error ? <p className="muted m-0 p-3 text-xs" role="alert">异动加载失败：{error}</p> : <LoadingState inline label="正在读取盘中异动…" className="px-4 py-4" />)
        : state?.kind === 'warming' ? <p className="muted m-0 p-3 text-xs" role="status">{state.label}</p>
          : state?.kind === 'unavailable' ? <p className="muted m-0 p-3 text-xs" title={state.detail}>{state.title}：{state.hint}</p>
            : state?.kind === 'empty' ? <p className="muted m-0 p-3 text-xs">{state.title}。{state.hint}</p>
              : <ul className="today-mini">{data.items.map((it, i) => (
                <li key={`${it.code}-${it.time}-${i}`} title={[it.desc, it.value].filter(Boolean).join(' ')}>
                  <div className="flex min-w-0 items-baseline gap-1.5">
                    <span className="mono shrink-0 text-[var(--ink-3)]">{it.time.slice(0, 5)}</span>
                    <SecName code={it.code} name={it.name} href={quoteHash({ kind: 'stock', code: it.code })} />
                    {it.mine && <span className="tag tag-info shrink-0">我的</span>}
                  </div>
                  <span />
                  <div className={`col-span-2 text-[var(--ink-2)] ${unusualDirClass(it.dir)}`}>{it.text || it.desc}</div>
                </li>
              ))}</ul>}
    </section>
  )
}

/** 值得关注：自选之外、按同类信号（选股方案）过去的表现排序，样本不足的不推荐。 */
export function WatchworthyPanel({ initial }: { initial?: Watchworthy } = {}) {
  // v4 P8：首页 bundle 里已取到时直接用，不再单独请求。
  const [data, setData] = useState<Watchworthy | null>(initial ?? null)
  const [error, setError] = useState('')
  const load = useCallback(async () => {
    try {
      setData(await api.homeWatchworthy())
      setError('')
    } catch (e) {
      setError(errText(e))
    }
  }, [])
  const primed = !!initial
  useEffect(() => { if (!primed) void load() }, [load, primed])
  const skipped = data?.skipped ?? []
  return (
    <section className="panel" aria-label="值得关注" data-ux-block="watchworthy">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold">值得关注</h2>
        <HelpTip helpKey="watchworthy" label="值得关注" />
        <span className="muted text-xs">不在自选里 · 带历史战绩</span>
        <a className="ml-auto text-xs" href={pageHref('screener')}>选股 →</a>
      </div>
      <p className="today-concl">按选股方案过去的表现排序，<b>样本不足或跑输基准的方案不推荐</b>{skipped.length ? `（${skipped.length} 个方案未推荐）` : ''}。</p>
      {!data ? (error ? <p className="muted m-0 p-3 text-xs" role="alert">值得关注加载失败：{error}</p> : <LoadingState inline label="正在读取候选…" className="px-4 py-4" />)
        : !data.sufficient ? <div className="p-3">
          <InsufficientState compact title="今天没有可推荐的候选"
            missing={data.reason || '选股方案的历史战绩还没算出来'}
            impact="看不到自选之外、有历史战绩支撑的候选"
            remedy="全市场日线到齐后，系统收盘后自动回测选股方案并记录每天的入选股"
            eta="收盘后自动"
            secondary={{ label: '看选股方案', href: '#/screener' }} />
          {skipped.length > 0 && <p className="muted m-0 mt-1 text-[11px]" title={skipped.map((s) => `${s.label}：${s.reason}`).join('\n')}>未推荐：{skipped.slice(0, 3).map((s) => s.label).join('、')}{skipped.length > 3 ? ' 等' : ''}（悬停看原因）</p>}
        </div>
          : <ul className="today-mini">{data.items.map((it) => (
            <li key={it.code}>
              <SecName code={it.code} name={it.name} href={quoteHash({ kind: 'stock', code: it.code })} />
              <span className={`mono ${toneOf(it.pct)}`}>{pctText(it.pct)}</span>
              <div className="col-span-2">
                <div>“{it.presetLabel}”方案{it.newEntry ? '今天新入选' : `前 ${it.rank} 名`}</div>
                <span className="tag tag-muted mt-0.5 whitespace-normal" title={`收盘日 ${it.tradeDate}`}>{watchTrackText(it)}</span>
              </div>
            </li>
          ))}</ul>}
    </section>
  )
}

const EVENT_HINT: Record<string, string> = {
  lockup: '解禁前后常有抛压', buyback: '回购通常偏利好', earnings_forecast: '业绩预告，留意与预期的差距',
}

/** 本周与我相关的事件（持仓与自选的解禁、回购、业绩预告等）。 */
export function WeekEventsPanel({ codes, names }: { codes: string[]; names: Record<string, string> }) {
  const [items, setItems] = useState<CalendarEvent[] | null>(null)
  const [error, setError] = useState('')
  const key = codes.join(',')
  useEffect(() => {
    if (!key) { setItems([]); return }
    let alive = true
    api.holdingEvents(key.split(',')).then((r) => { if (alive) { setItems(r.items ?? []); setError('') } }, (e) => { if (alive) setError(errText(e)) })
    return () => { alive = false }
  }, [key])
  const now = Date.now()
  const from = new Date(now + 8 * 3600_000).toISOString().slice(0, 10) // 北京时间今天
  const until = new Date(now + 8 * 3600_000 + 7 * 86400_000).toISOString().slice(0, 10)
  const week = (items ?? []).filter((e) => { const d = (e.date ?? e.start ?? '').slice(0, 10); return d >= from && d <= until }).slice(0, 8)
  return (
    <section className="panel" aria-label="本周与我相关的事件" data-ux-block="week-events">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold">本周与我相关的事件</h2>
        <HelpTip helpKey="week-events" label="本周与我相关的事件" />
        <span className="muted text-xs">持仓与自选 · 7 天内</span>
        <a className="ml-auto text-xs" href={pageHref('calendar')}>事件日历 →</a>
      </div>
      {error ? <p className="muted m-0 p-3 text-xs" role="alert">事件加载失败：{error}</p>
        : items === null ? <LoadingState inline label="正在读取事件…" className="px-4 py-4" />
          : week.length === 0 ? <p className="muted m-0 p-3 text-xs">{codes.length ? '持仓和自选 7 天内没有解禁、回购、业绩预告等事件。' : '加了自选或持仓后，这里列出它们 7 天内的公司事件。'}</p>
            : <table className="table static today-tbl">
              <thead><tr><th>日期</th><th>证券</th><th>事件</th></tr></thead>
              <tbody>{week.map((e) => (
                <tr key={String(e.id)}>
                  <td className="mono whitespace-nowrap">{(e.date ?? e.start ?? '').slice(5, 10)}</td>
                  <td className="w-[10rem] whitespace-nowrap">{e.code ? <SecName code={e.code} name={e.name || names[e.code]} href={quoteHash({ kind: 'stock', code: e.code })} /> : '全市场'}</td>
                  <td title={e.type ? EVENT_HINT[e.type] : undefined}>{e.title}</td>
                </tr>
              ))}</tbody>
            </table>}
    </section>
  )
}
