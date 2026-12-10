import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type TdxTopBoardResp, type TdxUnusualResp } from './api'
import { useLatest } from './hooks/useLatest'
import { quoteHash } from './quoteTargets'
import { fmtNumber } from './fmt'
import { beijingTimeLabel, flowSignClass, secLabel, shouldAutoRefresh, topBoardValueText, unusualCardState, unusualDirClass, unusualFreshness, unusualRefreshMs } from './tdxView'
import { EmptyState, LoadingState } from './ui/StateViews'

// T2：首页「今日市场」的盘中异动与涨跌排行卡片（数据源通达信）。
// 只在卡片进入视口后才请求；页面隐藏（document.hidden）时暂停自动刷新。
// 涨跌排行按需拉取 + 后端短缓存，交易时段每 60 秒刷新；盘中异动见 TDXUnusualCard（V2 后台采集）。
// 两张卡片可在「功能定制」里隐藏（模块键 tdxUnusual / tdxTopBoard，默认显示）。
// 所有文本纯文本渲染。

const TOP_TYPES = [
  { key: 'rise', label: '涨幅' },
  { key: 'fall', label: '跌幅' },
  { key: 'amplitude', label: '振幅' },
  { key: 'turnover', label: '换手' },
  { key: 'volumeRatio', label: '量比' },
] as const
type TopType = (typeof TOP_TYPES)[number]['key']

// 进入视口一次后即开始加载（命中后断开观察）。
function useVisibleOnce() {
  const ref = useRef<HTMLElement | null>(null)
  const [visible, setVisible] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el || visible) return
    if (typeof IntersectionObserver === 'undefined') { setVisible(true); return }
    const ob = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) { setVisible(true); ob.disconnect() }
    })
    ob.observe(el)
    return () => ob.disconnect()
  }, [visible])
  return { ref, visible }
}

// 模块开关：缺键视为显示（默认开），保存值 false 才隐藏；跟随功能定制的跨标签事件。
function useCardModules() {
  const [mods, setMods] = useState({ tdxUnusual: true, tdxTopBoard: true })
  useEffect(() => {
    const apply = (m: Record<string, boolean>) => setMods({ tdxUnusual: m.tdxUnusual !== false, tdxTopBoard: m.tdxTopBoard !== false })
    api.uiModules().then(apply, () => {})
    const onMods = (ev: Event) => {
      const detail = (ev as CustomEvent<Record<string, boolean>>).detail
      if (detail) apply(detail)
      else api.uiModules().then(apply, () => {})
    }
    window.addEventListener('mt-modules-changed', onMods)
    return () => window.removeEventListener('mt-modules-changed', onMods)
  }, [])
  return mods
}

function useAutoRefresh(visible: boolean, load: () => void) {
  useEffect(() => {
    if (!visible) return
    const timer = setInterval(() => { if (shouldAutoRefresh(Date.now(), document.hidden)) load() }, 60_000)
    return () => clearInterval(timer)
  }, [visible, load])
}

function SourceFooter({ resp }: { resp: { asOf: number; cached: boolean } }) {
  return <p className="muted mt-2 mb-0 text-xs">来源 通达信 · {beijingTimeLabel(resp.asOf)}（北京时间）{resp.cached ? ' · 缓存' : ''}</p>
}

// V2：异动由后台采集器每 20 秒增量更新，接口只读内存缓冲。卡片在交易时段每 15 秒刷新，
// 采集中（warming）每 2 秒重试；自选与持仓相关的排在前面，可切换“只看我的”。
// 原始错误串与协议原文只放在 title（悬停），界面显示白话。
function TDXUnusualCard() {
  const { ref, visible } = useVisibleOnce()
  const [mineOnly, setMineOnly] = useState(false)
  const [resp, setResp] = useState<TdxUnusualResp | null>(null)
  const [tick, setTick] = useState(0)
  const latest = useLatest()
  const load = useCallback(() => {
    const task = latest.start()
    api.tdxUnusual(20, task.signal, { mineOnly }).then(
      (r) => { if (task.current()) setResp(r) },
      (e: Error) => { if (task.current()) setResp({ available: false, reason: e.message, items: [], source: 'tdx-quote', asOf: 0, cached: false }) },
    )
  }, [latest, mineOnly])
  useEffect(() => { if (visible) { setResp(null); load() } }, [visible, load])
  useEffect(() => {
    if (!visible) return
    const delay = unusualRefreshMs(resp, Date.now(), document.hidden)
    // 不自动刷新时仍每 30 秒检查一次（交易时段开始、页面回到前台），只重算不请求。
    const timer = setTimeout(() => { if (delay != null) load(); else setTick((n) => n + 1) }, delay ?? 30_000)
    return () => clearTimeout(timer)
  }, [visible, resp, load, tick])
  const state = resp ? unusualCardState(resp, mineOnly) : null
  return (
    <section ref={ref} className="panel min-w-0 p-4" aria-label="盘中异动">
      <div className="panel-head mb-2 flex-wrap gap-2">
        <strong>盘中异动</strong>
        <div className="seg" role="group" aria-label="异动范围">
          <button type="button" className={`px-2.5 py-1 text-xs ${!mineOnly ? 'on' : ''}`} aria-pressed={!mineOnly} onClick={() => setMineOnly(false)}>全部</button>
          <button type="button" className={`px-2.5 py-1 text-xs ${mineOnly ? 'on' : ''}`} aria-pressed={mineOnly} onClick={() => setMineOnly(true)}>只看我的</button>
        </div>
      </div>
      {!resp || !state ? (visible ? <LoadingState inline label="正在读取盘中异动…" /> : <p className="muted m-0 text-xs">滚动到此处后加载</p>)
        : state.kind === 'warming' ? <LoadingState inline label={state.label} />
        : state.kind === 'unavailable' ? <div title={state.detail}><EmptyState title={state.title} hint={state.hint} className="py-4" /></div>
        : state.kind === 'empty' ? <EmptyState title={state.title} hint={state.hint} className="py-4" />
        : (
          <>
            {state.staleNote && <p className="warn-text m-0 mb-2 text-xs" title={state.staleDetail}>{state.staleNote}</p>}
            <div className="table-scroll max-h-[300px] overflow-y-auto">
              <table className="table static">
                <thead><tr><th>时间</th><th>名称</th><th>异动</th></tr></thead>
                <tbody>
                  {resp.items.map((item, index) => {
                    const label = secLabel(item.code, item.name)
                    return (
                      <tr key={`${item.market ?? ''}-${item.code}-${item.time}-${index}`}>
                        <td className="mono whitespace-nowrap">{item.time}</td>
                        <td className="whitespace-nowrap">
                          <a className="text-[var(--accent)] hover:underline" href={quoteHash({ kind: 'stock', code: item.code })}>
                            {label.text}{!label.pending && <span className="muted mono ml-1 text-xs">{item.code}</span>}
                          </a>
                          {item.mine && <span className="tag tag-cold ml-1 px-1.5 py-0 text-[10px]">我的</span>}
                        </td>
                        <td className={unusualDirClass(item.dir)} title={`${item.desc} ${item.value}`.trim()}>{item.text || `${item.desc} ${item.value}`.trim()}</td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </>
        )}
      {resp?.available && !resp.warming && (
        <p className="muted mt-2 mb-0 text-xs">来源 通达信 · 数据时间 {unusualFreshness(resp.asOf, resp.day, Date.now())} · 交易时段每 20 秒更新</p>
      )}
    </section>
  )
}

function TDXTopBoardCard() {
  const { ref, visible } = useVisibleOnce()
  const [type, setType] = useState<TopType>('rise')
  const [resp, setResp] = useState<TdxTopBoardResp | null>(null)
  const latest = useLatest()
  const load = useCallback(() => {
    const task = latest.start()
    api.tdxTopBoard(type, 10, task.signal).then(
      (r) => { if (task.current()) setResp(r) },
      (e: Error) => { if (task.current()) setResp({ available: false, reason: e.message, type, items: [], source: 'tdx-quote', asOf: 0, cached: false }) },
    )
  }, [latest, type])
  useEffect(() => { if (visible) { setResp(null); load() } }, [visible, load])
  useAutoRefresh(visible, load)
  return (
    <section ref={ref} className="panel min-w-0 p-4" aria-label="涨跌排行">
      <div className="panel-head mb-2"><strong>涨跌排行</strong><span className="muted text-xs">各 10 条 · 通达信</span></div>
      <div className="seg mb-2">
        {TOP_TYPES.map((t) => (
          <button key={t.key} type="button" className={`px-2.5 py-1 text-xs ${type === t.key ? 'on' : ''}`} onClick={() => setType(t.key)}>{t.label}</button>
        ))}
      </div>
      {!resp ? <p className="muted m-0 text-xs">{visible ? '加载中…' : '滚动到此处后加载'}</p>
        : !resp.available ? <p className="muted m-0 text-xs">涨跌排行暂不可用：{resp.reason || '未知原因'}</p>
        : resp.items.length === 0 ? <p className="muted m-0 text-xs">暂无数据</p> : (
        <div className="table-scroll">
          <table className="table static">
            <thead><tr><th>名称</th><th className="num">现价</th><th className="num">指标</th></tr></thead>
            <tbody>
              {resp.items.map((item) => (
                <tr key={`${item.market}-${item.code}`}>
                  <td className="whitespace-nowrap"><a className="text-[var(--accent)] hover:underline" href={quoteHash({ kind: 'stock', code: item.code })}>{item.name}</a></td>
                  <td className="num mono">{fmtNumber(item.price, 2)}</td>
                  <td className={`num mono ${flowSignClass(item.value)}`}>{topBoardValueText(type, item.value)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {resp?.available && <SourceFooter resp={resp} />}
    </section>
  )
}

export default function TdxMonitorSection() {
  const mods = useCardModules()
  if (!mods.tdxUnusual && !mods.tdxTopBoard) return null
  return (
    <div className="mt-4 grid gap-3 md:grid-cols-2">
      {mods.tdxUnusual && <TDXUnusualCard />}
      {mods.tdxTopBoard && <TDXTopBoardCard />}
    </div>
  )
}