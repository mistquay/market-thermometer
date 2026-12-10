import { useEffect, useId, useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import { ArrowRight, Clock, Search, X } from 'lucide-react'
import { api, type CustomStrategyItem, type SecurityHit, type StrategyIndex } from './api'
import { quoteHash, readRecentSecurities } from './quoteTargets'
import { cryptoHash, readPaletteVisits, rememberPaletteVisit, strategyHash, type PaletteVisit } from './paletteRoutes'
import { pageHref, resolveHash } from './navigationModel'

export type NavItem = { path: string; label: string; group: string; keywords?: string }
export type PaletteAction = { key: string; title: string; search: string; run: () => void }

type PaletteItem = {
  key: string
  section: string
  title: string
  detail: string
  href?: string
  run?: () => void
}

const kinds: Record<string, string> = { stock: '股票', fund: '场内 ETF', ofund: '场外基金', index: '指数', crypto: '加密交易对' }
const coinNames: Record<string, string> = { BTC: '比特币 Bitcoin', ETH: '以太坊 Ethereum', SOL: '索拉纳 Solana', XRP: '瑞波币 Ripple' }
const normalize = (value: string) => value.normalize('NFKC').trim().toLowerCase()

/**
 * seed：键盘精灵（V7）在页面上直接敲的字符。面板懒加载期间 App 继续往里追加，挂载时一次性取走写进搜索框。
 */
export default function CommandPalette({ onClose, items, actions, seed }: { onClose: () => void; items: NavItem[]; actions: PaletteAction[]; seed?: RefObject<string | null> }) {
  const [query, setQuery] = useState(() => seed?.current ?? '')
  const [matches, setMatches] = useState<{ term: string; hits: SecurityHit[] }>({ term: '', hits: [] })
  const [library, setLibrary] = useState<{ strategies: CustomStrategyItem[]; indices: StrategyIndex[] }>({ strategies: [], indices: [] })
  const [symbols, setSymbols] = useState<string[]>([])
  const [recent] = useState(() => [
    ...readPaletteVisits(),
    ...readRecentSecurities().map(s => ({ href: quoteHash(s), title: `${s.code} ${s.name}`.trim(), detail: kinds[s.kind] ?? s.kind })),
  ])
  const [activeKey, setActiveKey] = useState('')
  const dialog = useRef<HTMLDialogElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const closeButton = useRef<HTMLButtonElement>(null)
  const listId = useId()
  const idFor = (index: number) => `${listId}-${index}`

  useEffect(() => {
    const el = dialog.current
    const before = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
    el?.showModal()
    input.current?.focus()
    if (seed?.current != null) {
      const typed = seed.current
      seed.current = null
      setQuery(typed)
    }
    return () => { el?.close(); before?.focus({ preventScroll: true }) }
  }, [seed])

  const cryptoEnabled = items.some(item => item.path === 'crypto')
  const backtestEnabled = items.some(item => item.path === 'backtest')
  useEffect(() => {
    const request = new AbortController()
    api.customStrategies(request.signal).then(({ items, indices }) => {
      if (!request.signal.aborted) setLibrary({ strategies: items ?? [], indices: indices ?? [] })
    }, () => {})
    if (cryptoEnabled) api.crypto(request.signal).then(result => {
      if (!request.signal.aborted && result.configured) setSymbols(result.symbols)
    }, () => {})
    return () => request.abort()
  }, [cryptoEnabled])

  const q = normalize(query)
  useEffect(() => {
    if (!q) return
    const request = new AbortController()
    const timer = window.setTimeout(() => {
      api.searchSecurities(q, request.signal).then(({ items }) => {
        if (!request.signal.aborted) setMatches({ term: q, hits: items ?? [] })
      }, () => { if (!request.signal.aborted) setMatches({ term: q, hits: [] }) })
    }, 150)
    return () => { request.abort(); window.clearTimeout(timer) }
  }, [q])

  const match = (...values: (string | undefined)[]) => values.some(value => value && normalize(value).includes(q))
  const belongsToEnabledPage = (href: string) => items.some(page => page.path === resolveHash(href).page)
  const recentItems: PaletteItem[] = []
  if (!q) {
    const unique = new Map<string, PaletteVisit>()
    for (const item of recent) {
      if (belongsToEnabledPage(item.href) && !unique.has(item.href)) unique.set(item.href, item)
    }
    recentItems.push(...[...unique.values()].slice(0, 6).map(item => ({ ...item, key: `recent:${item.href}`, section: '最近访问' })))
  }
  const navItems = items.filter(item => !q || match(item.label, item.path, item.group, item.keywords)).map(item => ({
    key: `page:${item.path}`, section: '页面导航', title: item.label, detail: item.group, href: pageHref(item.path),
  }))
  const actionItems = actions.filter(action => !q || match(action.title, action.search)).map(action => ({
    ...action, section: '快捷指令', detail: '',
  }))
  const securities: PaletteItem[] = []
  const strategies: PaletteItem[] = []
  if (q) {
    const local = matches.term === q ? matches.hits : []
    const securitiesByKind = [
      ...library.indices.filter(index => match(index.code, index.name)).map(index => ({ ...index, kind: 'index' })),
      ...symbols.flatMap(code => {
        const name = coinNames[code.replace(/(USDT|USDC|FDUSD|USD)$/, '')] ?? ''
        return match(code, name) ? [{ code, name, kind: 'crypto' }] : []
      }),
      ...local,
    ]
    securitiesByKind.sort((a, b) => Number(normalize(b.code) === q) - Number(normalize(a.code) === q))
    securities.push(...securitiesByKind.slice(0, 14).map(sec => ({
      key: `security:${sec.kind}:${sec.code}`, section: '秒切看盘', title: `${sec.code} ${sec.name}`.trim(), detail: kinds[sec.kind],
      href: sec.kind === 'crypto' ? cryptoHash(sec.code) : quoteHash(sec),
    })))
    if (backtestEnabled) strategies.push(...library.strategies.filter(item => match(item.name, item.description, item.spec.rotation ? '轮动 rotation' : '自定义 custom')).slice(0, 10).map(item => ({
      key: `strategy:${item.id}`, section: '已保存策略', title: item.name, detail: item.spec.rotation ? '轮动策略' : '自定义策略',
      href: strategyHash(item.id, Boolean(item.spec.rotation)),
    })))
  }

  const commands = q ? [...securities, ...strategies, ...actionItems, ...navItems]
    : [...recentItems, ...navItems.slice(0, 4), ...actionItems, ...navItems.slice(4).map(item => ({ ...item, section: '更多页面' }))]
  const active = Math.max(0, commands.findIndex(item => item.key === activeKey))
  const activeID = commands.length > 0 ? idFor(active) : undefined
  useEffect(() => { if (activeID) document.getElementById(activeID)?.scrollIntoView({ block: 'nearest' }) }, [activeID])

  const dismiss = () => {
    dialog.current?.close()
    onClose()
  }
  const select = (item: PaletteItem) => {
    dismiss()
    if (item.href) {
      rememberPaletteVisit({ href: item.href, title: item.title, detail: item.detail })
      location.hash = item.href
    } else item.run?.()
  }
  const keyboard = (event: KeyboardEvent<HTMLDialogElement>) => {
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Tab') {
      event.preventDefault()
      if (document.activeElement === input.current) closeButton.current?.focus()
      else input.current?.focus()
    }
    if (event.target !== input.current) return
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      if (!commands.length) return
      const next = (active + (event.key === 'ArrowDown' ? 1 : -1) + commands.length) % commands.length
      setActiveKey(commands[next].key)
    }
    if (event.key === 'Enter' && commands[active]) {
      event.preventDefault()
      select(commands[active])
    }
  }

  return <dialog ref={dialog} aria-label="投研命令面板" aria-modal="true" onKeyDown={keyboard}
    onCancel={event => { event.preventDefault(); dismiss() }} onClick={event => { if (event.target === dialog.current) dismiss() }}
    className="mx-auto mt-[min(10vh,5rem)] mb-0 w-[min(38rem,calc(100%-1.5rem))] max-w-none overflow-hidden rounded-xl border border-[var(--line-strong)] bg-[var(--panel)] p-0 text-[var(--ink)] shadow-[var(--shadow-md)] backdrop:bg-black/55 backdrop:backdrop-blur-xs">
    <div className="flex items-center gap-3 border-b border-[var(--line)] px-4 py-3">
      <Search aria-hidden className="h-4 w-4 shrink-0 text-[var(--ink-2)]" />
      <input ref={input} value={query} role="combobox" aria-label="搜索证券、策略、指令或页面" aria-expanded="true" aria-controls={listId} aria-autocomplete="list" aria-activedescendant={activeID}
        onChange={event => { setQuery(event.target.value); setActiveKey('') }} placeholder="搜代码、名称、拼音首字母、策略，或输入快捷指令…"
        className="w-full border-0 bg-transparent text-sm text-[var(--ink)] placeholder:text-[var(--ink-3)] focus:outline-none" />
      <button ref={closeButton} type="button" className="btn btn-ghost" aria-label="关闭命令面板" onClick={dismiss}><X size={16} /></button>
    </div>
    <div className="max-h-[min(60dvh,28rem)] overflow-y-auto p-2">
      <ul id={listId} role="listbox" aria-label="命令结果" className="m-0 list-none space-y-0.5 p-0">
        {commands.map((item, index) => <li key={item.key} role="presentation">
          {(index === 0 || commands[index - 1].section !== item.section) && <div className="px-3 pt-2 pb-1 text-[11px] font-medium text-[var(--ink-3)]">{item.section}</div>}
          <div id={idFor(index)} role="option" aria-selected={index === active} onMouseMove={() => setActiveKey(item.key)} onMouseDown={event => event.preventDefault()} onClick={() => select(item)}
            className={`flex cursor-pointer items-center justify-between gap-3 rounded-lg px-3 py-2 text-sm ${index === active ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'text-[var(--ink)] hover:bg-[var(--panel-2)]'}`}>
            <span className="flex min-w-0 items-center gap-2"><span className="truncate font-medium">{item.title}</span>{item.section === '最近访问' && <Clock size={12} className="shrink-0 muted" aria-hidden />}</span>
            <span className="flex shrink-0 items-center gap-2 text-xs text-[var(--ink-2)]">{item.detail}{index === active && <ArrowRight size={14} aria-hidden />}</span>
          </div>
        </li>)}
      </ul>
      {commands.length === 0 && <div className="py-8 text-center text-xs muted" role="status">{q && matches.term !== q ? '正在搜索…' : '暂无匹配结果'}</div>}
    </div>
    <div className="border-t border-[var(--line)] bg-[var(--bg-subtle)] px-4 py-2 text-[11px] text-[var(--ink-3)]">↑↓ 选择 · Enter 执行 · Esc 关闭</div>
  </dialog>
}
