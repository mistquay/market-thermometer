import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Info } from 'lucide-react'
import { termDefinition } from '../glossary'
import { AIM_LABEL } from '../help/aims'
import type { HelpEntry } from '../help/registry'
import { pageHref } from '../navigationModel'
import { placePopover } from './controlsModel'
import { useHelpRegistry } from './helpLoader'
import { cx } from './stateViewsModel'

/** 一条帮助的内容卡片：这块是什么 · 怎么帮你买卖（四问）· 数据从哪来 · 战绩在哪看 · 相关术语。 */
export function HelpCard({ entry, headingId }: { entry: HelpEntry; headingId?: string }) {
  return (
    <div className="help-card">
      <div className="help-card-head">
        <h4 id={headingId}>{entry.title}</h4>
        <span className="help-aim" title="四问检验：这块帮你做哪件事">帮你{AIM_LABEL[entry.aim]}</span>
      </div>
      <dl>
        <div><dt>这块是什么</dt><dd>{entry.what}</dd></div>
        <div><dt>怎么帮你买卖</dt><dd>{entry.helps}</dd></div>
        <div><dt>数据从哪来、多久更新</dt><dd>{entry.source}</dd></div>
        <div>
          <dt>战绩在哪看</dt>
          <dd>{entry.track}{entry.trackPage && <> <a href={pageHref(entry.trackPage)}>去看 →</a></>}</dd>
        </div>
        {entry.terms && entry.terms.length > 0 && (
          <div>
            <dt>相关术语</dt>
            <dd>
              <ul>{entry.terms.map((k) => { const term = termDefinition(k); return <li key={k}><b>{term.name}</b>：{term.text}</li> })}</ul>
            </dd>
          </div>
        )}
      </dl>
    </div>
  )
}

export type HelpTipProps = {
  /** 帮助注册表的键，与面板的 data-ux-block 一致。 */
  helpKey: string
  /** 按钮的可读名称里用的面板名（不传时读屏读“这块是做什么的”）。 */
  label?: string
  defaultOpen?: boolean
  className?: string
}

/**
 * 面板标题旁的 ⓘ（v4 方案第 9 节②）：点开浮层说明“这块是什么、怎么帮你买卖、数据从哪来、战绩在哪看、相关术语”。
 * 非模态浮层：Esc 或点外面关闭并把焦点还给按钮；浮层挂在 body 上，不被面板的 overflow 裁掉。
 * 帮助内容第一次点开时才加载（ui/helpLoader）。
 */
export function HelpTip({ helpKey, label, defaultOpen = false, className }: HelpTipProps) {
  const [open, setOpen] = useState(defaultOpen)
  const [registry, failed] = useHelpRegistry(open)
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null)
  // 浮层挂载点：按钮在打开的 <dialog> 里时挂进这个弹窗（否则会被顶层弹窗盖住、点不到），否则挂在 body。
  const [host, setHost] = useState<HTMLElement | null>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const popRef = useRef<HTMLDivElement>(null)
  const focusOnReady = useRef(false)
  const popId = useId()
  const headingId = useId()
  const entry = registry?.helpFor(helpKey)

  useLayoutEffect(() => {
    if (!open) return
    const place = () => {
      const anchor = buttonRef.current?.getBoundingClientRect()
      const pop = popRef.current
      if (!anchor || !pop) return
      const at = placePopover(anchor, { width: pop.offsetWidth, height: pop.offsetHeight }, { width: window.innerWidth, height: window.innerHeight })
      setPos({ top: at.top, left: at.left })
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [open, entry, failed])

  useEffect(() => {
    if (!open) return
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Node | null
      if (target && (popRef.current?.contains(target) || buttonRef.current?.contains(target))) return
      setOpen(false)
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      // 只关浮层：不让 Esc 继续关掉浮层所在的弹窗（dialog 的 cancel 是 keydown 的默认动作）。
      event.preventDefault()
      event.stopPropagation()
      setOpen(false)
      buttonRef.current?.focus()
    }
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onPointer)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  useEffect(() => {
    if (open && focusOnReady.current && (entry || failed)) {
      focusOnReady.current = false
      popRef.current?.focus()
    }
  }, [open, entry, failed])

  const toggle = () => {
    focusOnReady.current = !open
    setPos(null)
    setHost(buttonRef.current?.closest<HTMLElement>('dialog[open]') ?? null)
    setOpen((value) => !value)
  }

  const body = failed
    ? <p className="help-card m-0">帮助内容没有加载出来，请刷新页面后再试。</p>
    : !registry
      ? <p className="help-card m-0">正在加载说明…</p>
      : entry
        ? <HelpCard entry={entry} headingId={headingId} />
        : <p className="help-card m-0">这块暂时还没有说明。</p>

  return (
    <>
      <button ref={buttonRef} type="button" className={cx('help-tip-btn', className)} data-help-key={helpKey}
        aria-label={label ? `${label}：这块是做什么的` : '这块是做什么的'} aria-expanded={open} aria-controls={open ? popId : undefined} aria-haspopup="dialog"
        title="这块是做什么的" onClick={toggle}>
        <Info size={14} aria-hidden="true" />
      </button>
      {open && typeof document !== 'undefined' && createPortal(
        <div ref={popRef} id={popId} role="dialog" aria-labelledby={entry ? headingId : undefined} aria-label={entry ? undefined : '说明'} tabIndex={-1}
          className="help-pop" style={{ top: pos?.top ?? -9999, left: pos?.left ?? -9999, visibility: pos ? 'visible' : 'hidden' }}>
          {body}
        </div>,
        host ?? document.body,
      )}
    </>
  )
}
