import { lazy, Suspense, useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { glossary, LABEL_TERMS, termLabel, type GlossaryKey } from '../glossary'
import { aiPageContext } from '../aiChat'
import { placePopover } from './controlsModel'
import { termExampleSubject } from './termExampleModel'

// v4 P13：能用当前股票举例的术语，悬停浮层里多一个“用当前这只举个例子”（解读卡懒加载）。
const TermExample = lazy(() => import('./TermExample'))

/** 带白话解释的术语：虚线下划线，悬停（或键盘聚焦）显示解释。 */
export function Term({ k, children }: { k: GlossaryKey; children: ReactNode }) {
  const text = glossary(k)
  const subject = termExampleSubject(k, aiPageContext(location.hash))
  if (subject) return <ExampleTerm k={k} text={text} subject={subject}>{children}</ExampleTerm>
  return (
    <span title={text} aria-label={`${typeof children === 'string' ? children : ''}：${text}`} tabIndex={0}
      className="cursor-help underline decoration-dotted decoration-[var(--ink-3)] underline-offset-2">
      {children}
    </span>
  )
}

/**
 * 当前页面有一只股票时的术语：悬停或聚焦打开浮层（白话解释 + “用当前这只举个例子”），移开或 Esc 关闭。
 * 浮层挂在 body 上（表头的 overflow 不会裁掉它），位置跟着术语走。
 */
function ExampleTerm({ k, text, subject, children }: { k: GlossaryKey; text: string; subject: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  const [example, setExample] = useState(false)
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null)
  const anchor = useRef<HTMLSpanElement>(null)
  const pop = useRef<HTMLDivElement>(null)
  const timer = useRef(0)
  const popId = useId()
  const label = termLabel(k)
  const code = subject.split(':')[1]

  const show = () => { window.clearTimeout(timer.current); timer.current = window.setTimeout(() => setOpen(true), 150) }
  const hide = () => { window.clearTimeout(timer.current); timer.current = window.setTimeout(() => { setOpen(false); setExample(false) }, 250) }
  useEffect(() => () => window.clearTimeout(timer.current), [])

  useLayoutEffect(() => {
    if (!open) return
    const place = () => {
      const rect = anchor.current?.getBoundingClientRect()
      const el = pop.current
      if (!rect || !el) return
      const at = placePopover(rect, { width: el.offsetWidth, height: el.offsetHeight }, { width: window.innerWidth, height: window.innerHeight })
      setPos({ top: at.top, left: at.left })
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => { window.removeEventListener('resize', place); window.removeEventListener('scroll', place, true) }
  }, [open, example])

  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.preventDefault()
      setOpen(false)
      setExample(false)
      anchor.current?.focus()
    }
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Node | null
      if (!target || anchor.current?.contains(target) || pop.current?.contains(target)) return
      // 解读卡里 ⓘ 的说明浮层也挂在 body 上，点它不算点外面。
      if (target instanceof Element && target.closest('.help-pop')) return
      setOpen(false)
      setExample(false)
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onPointer)
    return () => { document.removeEventListener('keydown', onKey); document.removeEventListener('pointerdown', onPointer) }
  }, [open])

  return (
    <>
      <span ref={anchor} tabIndex={0} aria-describedby={open ? popId : undefined} aria-label={`${typeof children === 'string' ? children : label}：${text}`}
        onMouseEnter={show} onMouseLeave={hide} onFocus={() => setOpen(true)} onClick={() => setOpen(true)}
        className="cursor-help underline decoration-dotted decoration-[var(--ink-3)] underline-offset-2">
        {children}
      </span>
      {open && typeof document !== 'undefined' && createPortal(
        <div ref={pop} id={popId} role="tooltip" className="help-pop" onMouseEnter={show} onMouseLeave={hide}
          style={{ top: pos?.top ?? -9999, left: pos?.left ?? -9999, visibility: pos ? 'visible' : 'hidden' }}>
          <div className="help-card">
            <div className="help-card-head"><h4>{label}</h4></div>
            <p className="m-0">{text}</p>
            {!example && (
              <button type="button" className="btn mt-2 h-7 px-2.5 text-xs" onClick={() => setExample(true)}>
                用当前这只举个例子（{code}）
              </button>
            )}
          </div>
          {example && (
            <Suspense fallback={<p className="help-card m-0">正在读取 {code} 的数据…</p>}>
              <TermExample subject={subject} label={label} />
            </Suspense>
          )}
        </div>,
        anchor.current?.closest<HTMLElement>('dialog[open]') ?? document.body,
      )}
    </>
  )
}

/** 已有的指标标签：有对应术语时带解释，否则原样输出。 */
export function TermLabel({ label }: { label: string }) {
  const k = LABEL_TERMS[label]
  return k ? <Term k={k}>{label}</Term> : <>{label}</>
}
