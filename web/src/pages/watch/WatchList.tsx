// V10 左栏：自选 / 持仓 / 最近 / 指数 / 基金。每行名称、代码、现价、涨跌幅；价格变化时整行闪一下（600ms）。
// ↑↓ 在列表里移动并直接打开（焦点不在输入框时全页生效），回车打开当前高亮行。
import { memo, useEffect, useRef, useState } from 'react'
import { quoteKey, useQuoteSnap } from '../../hooks/quoteStore'
import { cleanSecName, NAME_PENDING } from '../../ui/secNameModel'
import { engineCode, hasRealtime } from './liveModel'
import { flashDir, priceDigits, stepIndex, type SecRef } from './watchModel'

export type WatchGroup = { key: string; label: string; items: SecRef[]; empty: string }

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
        <strong>{group?.label ?? '自选'}</strong>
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
        <div className="wl-empty">{group?.empty ?? '暂无证券'}</div>
      )}
      {group?.key === 'watch' && items.length > 0 && <div className="wl-foot">点名称打开；顶部搜索框可加任意代码</div>}
    </section>
  )
}
