import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type TdxTopBoardResp, type TdxUnusualResp } from './api'
import { useLatest } from './hooks/useLatest'
import { quoteHash } from './quoteTargets'
import { SecName } from './ui/SecName'
import { fmtNumber } from './fmt'
import { beijingTimeLabel, flowSignClass, shouldAutoRefresh, topBoardValueText } from './tdxView'

// T2：首页「今日市场」的盘中异动与涨跌排行卡片（数据源通达信，按需拉取 + 后端短缓存）。
// 只在卡片进入视口后才请求；交易时段内每 60 秒自动刷新，页面隐藏（document.hidden）时暂停。
// 两张卡片可在「功能定制」里隐藏（模块键 tdxUnusual / tdxTopBoard，默认显示）。
// 所有文本纯文本渲染；available=false 只显示一行灰字。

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

function TDXUnusualCard() {
  const { ref, visible } = useVisibleOnce()
  const [resp, setResp] = useState<TdxUnusualResp | null>(null)
  const latest = useLatest()
  const load = useCallback(() => {
    const task = latest.start()
    api.tdxUnusual(20, task.signal).then(
      (r) => { if (task.current()) setResp(r) },
      (e: Error) => { if (task.current()) setResp({ available: false, reason: e.message, items: [], source: 'tdx-quote', asOf: 0, cached: false }) },
    )
  }, [latest])
  useEffect(() => { if (visible) load() }, [visible, load])
  useAutoRefresh(visible, load)
  return (
    <section ref={ref} className="panel min-w-0 p-4" aria-label="盘中异动">
      <div className="panel-head mb-2"><strong>盘中异动</strong><span className="muted text-xs">最近 20 条 · 通达信</span></div>
      {!resp ? <p className="muted m-0 text-xs">{visible ? '加载中…' : '滚动到此处后加载'}</p>
        : !resp.available ? <p className="muted m-0 text-xs">盘中异动暂不可用：{resp.reason || '未知原因'}</p>
        : resp.items.length === 0 ? <p className="muted m-0 text-xs">暂无异动</p> : (
        <div className="table-scroll max-h-[300px] overflow-y-auto">
          <table className="table static">
            <thead><tr><th>时间</th><th>名称</th><th>描述</th><th className="num">数值</th></tr></thead>
            <tbody>
              {resp.items.map((item, index) => (
                <tr key={`${item.code}-${item.time}-${index}`}>
                  <td className="mono whitespace-nowrap">{item.time}</td>
                  <td className="whitespace-nowrap"><SecName className="text-[var(--accent)]" code={item.code} name={item.name} href={quoteHash({ kind: 'stock', code: item.code })} /></td>
                  <td>{item.desc}</td>
                  <td className="num mono">{item.value}</td>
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
                  <td className="whitespace-nowrap"><SecName className="text-[var(--accent)]" code={item.code} name={item.name} href={quoteHash({ kind: 'stock', code: item.code })} /></td>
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