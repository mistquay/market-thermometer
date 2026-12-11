// V10 左栏：自选 / 持仓 / 最近 / 指数 / 基金。每行名称、代码、现价、涨跌幅；价格变化时整行闪一下（600ms）。
// ↑↓ 在列表里移动并直接打开（焦点不在输入框时全页生效），回车打开当前高亮行。
// v4 P9：自选与持仓分组底部加汇总行（当日加权涨跌、贡献最大的 3 只）。
import { lazy, memo, Suspense, useEffect, useRef, useState } from 'react'
import { quoteKey, quoteStore, useNow, useQuoteSnap } from '../../hooks/quoteStore'
import { HelpTip } from '../../ui/HelpTip'
import { pageHref } from '../../navigationModel'
import type { WatchPreviewItem } from '../../api/types'
import { cleanSecName, NAME_PENDING } from '../../ui/secNameModel'
import { engineCode, hasRealtime } from './liveModel'
import { flashDir, priceDigits, stepIndex, watchSummary, type SecRef, type SummaryItem } from './watchModel'

/**
 * qty：持仓数量（kind:code → 股数），有它时汇总行按持仓市值加权。
 * emptyAdd（v4 P14）：列表为空时给下一步（从选股方案添加、粘贴代码批量添加），加入成功后用它把新证券放进列表。
 */
export type WatchGroup = { key: string; label: string; items: SecRef[]; empty: string; qty?: Record<string, number>; emptyAdd?: (items: WatchPreviewItem[]) => void }

// v4 P14：粘贴代码批量加自选的弹窗只在点开时加载。
const PasteWatchDialog = lazy(() => import('../../onboarding/PasteWatchDialog'))

const signedPct = (v: number) => `${v > 0 ? '+' : v < 0 ? '−' : ''}${Math.abs(v * 100).toFixed(2)}%`

const Row = memo(function Row({ item, active, onOpen }: { item: SecRef; active: boolean; onOpen: (item: SecRef) => void }) {
  const realtime = hasRealtime(item.kind, item.code)
  const snap = useQuoteSnap(realtime ? quoteKey(item.kind, engineCode(item.kind, item.code)) : null)
  const ref = useRef<HTMLLIElement>(null)
  const last = useRef<number | undefined>(undefined)
  useEffect(() => {
    if (!snap) return
    const dir = flashDir(last.current, snap.price)
    last.current = snap.price
    const el = ref.current
    if (!dir || !el) return
    el.classList.remove('flash-up', 'flash-down')
    void el.offsetWidth // 重新触发动画
    el.classList.add(dir === 'up' ? 'flash-up' : 'flash-down')
  }, [snap])
  useEffect(() => { if (active) ref.current?.scrollIntoView({ block: 'nearest' }) }, [active])
  const name = cleanSecName(item.code, snap?.name || item.name)
  const d = priceDigits(item.kind)
  const chg = snap && snap.preClose > 0 ? snap.price / snap.preClose - 1 : null
  const tone = chg === null ? '' : chg > 0 ? 'up' : chg < 0 ? 'down' : ''
  return (
    <li ref={ref} role="option" aria-selected={active} className="wl-row" onClick={() => onOpen(item)} title={`${name || item.code} ${item.code}`}>
      <span className="n">{name || <span className="wait">{NAME_PENDING}</span>}</span>
      <span className={`p ${tone}`}>{snap && snap.price > 0 ? snap.price.toFixed(d) : realtime ? <span className="wait">取价中</span> : <span className="wait">无实时</span>}</span>
      <span className="c">{item.code}</span>
      <span className={`r ${tone}`}>{chg !== null ? signedPct(chg) : ''}</span>
    </li>
  )
})


const contribText = (v: number) => `${v > 0 ? '+' : v < 0 ? '−' : ''}${Math.abs(v * 100).toFixed(2)}`

/** v4 P9：列表汇总行——当日加权涨跌（自选等权、持仓按市值加权）与贡献最大的 3 只；每 3 秒按最新快照重算。 */
function SummaryRow({ group, onOpen }: { group: WatchGroup; onOpen: (item: SecRef) => void }) {
  useNow(3000)
  const items: SummaryItem[] = group.items.map((it) => {
    const snap = hasRealtime(it.kind, it.code) ? quoteStore.get(quoteKey(it.kind, engineCode(it.kind, it.code))) : undefined
    const pct = snap && snap.preClose > 0 && snap.price > 0 ? snap.price / snap.preClose - 1 : null
    const qty = group.qty?.[`${it.kind}:${it.code}`]
    return { kind: it.kind, code: it.code, name: cleanSecName(it.code, snap?.name || it.name), pct, weight: qty && snap && snap.price > 0 ? qty * snap.price : null }
  })
  const s = watchSummary(items, !!group.qty)
  const tone = s.pct === null ? '' : s.pct > 0 ? 'up' : s.pct < 0 ? 'down' : ''
  return (
    <div className="wl-sum" data-ux-block="watchlist-summary" aria-label="列表汇总">
      <div className="wl-sum-main">
        <span className="k" title={s.weighted ? '按持仓数量 × 现价加权' : '自选没有仓位，按每只同等权重平均'}>{s.weighted ? '今日加权涨跌' : '今日平均涨跌（等权）'}</span>
        <b className={`mono ${tone}`}>{s.pct === null ? '等待行情' : signedPct(s.pct)}</b>
        <span className="k">{s.quoted}/{s.total} 只有行情</span>
      </div>
      {s.top.length > 0 && (
        <div className="wl-sum-top" title="对汇总涨跌的贡献（百分点）：权重 × 当日涨跌，几只相加等于汇总涨跌">
          <span className="k">贡献最大</span>
          {s.top.map((t) => (
            <button key={`${t.kind}:${t.code}`} type="button" onClick={() => onOpen({ kind: t.kind, code: t.code, name: t.name })} title={`${t.name || t.code} ${t.code}：今日 ${signedPct(t.pct)}，贡献 ${contribText(t.contrib)} 个百分点`}>
              <span className="n">{t.name || t.code}</span><span className={`mono ${t.contrib > 0 ? 'up' : 'down'}`}>{contribText(t.contrib)}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

export function WatchList({ groups, groupKey, onGroup, current, onOpen }: {
  groups: WatchGroup[]
  groupKey: string
  onGroup: (key: string) => void
  current: { kind: string; code: string } | null
  onOpen: (item: SecRef) => void
}) {
  const group = groups.find((g) => g.key === groupKey) ?? groups[0]
  const items = group?.items ?? []
  const activeIndex = items.findIndex((it) => it.kind === current?.kind && it.code === current?.code)
  const [cursor, setCursor] = useState(-1)
  const [pasting, setPasting] = useState(false)
  const shown = activeIndex >= 0 ? activeIndex : cursor
  const latest = useRef({ items, shown, onOpen })
  latest.current = { items, shown, onOpen }

  // ↑↓ 切换、回车打开：焦点在输入框、下拉或对话框里时不抢键。
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey || e.ctrlKey || e.metaKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown' && e.key !== 'Enter')) return
      const t = e.target as HTMLElement | null
      if (t && (t.closest('input, textarea, select, [contenteditable="true"], [role="dialog"], [role="listbox"]:not(.wl-list)') || t.isContentEditable)) return
      const { items: list, shown: at, onOpen: open } = latest.current
      if (!list.length) return
      if (e.key === 'Enter') {
        if (at >= 0 && t?.closest('.wl-list')) { e.preventDefault(); open(list[at]) }
        return
      }
      e.preventDefault()
      const next = stepIndex(list.length, at, e.key === 'ArrowDown' ? 1 : -1)
      setCursor(next)
      open(list[next])
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  return (
    <section className="panel wl" aria-label="自选列表" data-ux-block="watchlist">
      <div className="panel-head border-b border-[var(--line)]">
        <span className="inline-flex items-center gap-1"><strong>{group?.label ?? '自选'}</strong><HelpTip helpKey="watchlist" label="自选列表" /></span>
        <span className="watch-meta">{items.length} 只 · ↑↓ 切换</span>
      </div>
      <div className="wl-groups" role="tablist" aria-label="列表分组">
        {groups.map((g) => (
          <button key={g.key} type="button" aria-pressed={g.key === group?.key} onClick={() => onGroup(g.key)} title={`${g.label}（${g.items.length}）`}>{g.label}</button>
        ))}
      </div>
      {items.length ? (
        <ul className="wl-list" role="listbox" tabIndex={0} aria-label={`${group?.label ?? ''}证券，上下方向键切换`}>
          {items.map((it, i) => <Row key={`${it.kind}:${it.code}`} item={it} active={i === shown} onOpen={onOpen} />)}
        </ul>
      ) : (
        <div className="wl-empty">
          {group?.empty ?? '暂无证券'}
          {group?.emptyAdd && (
            <div className="mt-2 flex flex-wrap gap-1.5">
              <a className="btn btn-primary h-7 px-2 text-xs" href={pageHref('screener')}>从选股方案添加</a>
              <button type="button" className="btn btn-ghost h-7 px-2 text-xs" onClick={() => setPasting(true)}>粘贴代码批量添加</button>
            </div>
          )}
          {pasting && group?.emptyAdd && <Suspense fallback={null}><PasteWatchDialog onClose={() => setPasting(false)} onAdded={group.emptyAdd} /></Suspense>}
        </div>
      )}
      {(group?.key === 'watch' || group?.key === 'hold') && items.length > 0 && <SummaryRow group={group} onOpen={onOpen} />}
      {group?.key === 'watch' && items.length > 0 && <div className="wl-foot">点名称打开；顶部搜索框可加任意代码</div>}
    </section>
  )
}
