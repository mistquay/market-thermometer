import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { useToastHost } from './Feedback'
import { FOCUSABLE_SELECTOR, cancelHandler, isBackdropEvent, openModal, trapFocusTarget } from './modalModel'

// WP-10：共享模态弹窗，基于原生 <dialog>（showModal 自带顶层渲染、背景 inert 与 role=dialog）。
// - Esc 关闭、点遮罩关闭，都统一回调 onClose，由调用方卸载组件；
// - Tab / Shift+Tab 在弹窗内循环（焦点陷阱）；
// - 卸载时关闭 dialog，并把焦点还给打开前的触发元素。
// 调用方按条件渲染 <Modal>，不需要 open 属性。

const SIZE_CLASS = {
  md: 'max-w-md',
  lg: 'max-w-lg',
  xl: 'max-w-xl',
  '3xl': 'max-w-3xl',
} as const

export type ModalProps = {
  title: ReactNode
  onClose: () => void
  children: ReactNode
  /** 标题下方的一行说明。 */
  description?: ReactNode
  /** 标题左侧的图标。 */
  icon?: ReactNode
  /** 固定在底部的操作区（不随内容滚动）。 */
  footer?: ReactNode
  size?: keyof typeof SIZE_CLASS
  /** 右上角关闭按钮的可读名称。 */
  closeLabel?: string
  bodyClassName?: string
  /** 点遮罩是否关闭；向导这类需要明确完成的流程可关掉（Esc 与关闭按钮仍可用）。 */
  dismissOnBackdrop?: boolean
  /** 默认整个正文区滚动；传 false 时正文区是不滚动的 flex 列，由内容自己安排滚动区与固定操作区。 */
  scrollBody?: boolean
}

export function Modal({ title, onClose, children, description, icon, footer, size = 'md', closeLabel = '关闭', bodyClassName = '', dismissOnBackdrop = true, scrollBody = true }: ModalProps) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const mounted = useRef(false)
  const titleId = useId()
  const descriptionId = useId()
  const registerToastHost = useToastHost()

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return
    mounted.current = true
    const cleanup = openModal(dialog, document.activeElement)
    // 打开期间 toast 渲染进本弹窗，避免被顶层遮罩压住（见 Feedback.useToastHost）。
    const unregisterToastHost = registerToastHost(dialog)
    return () => {
      mounted.current = false
      unregisterToastHost()
      cleanup()
    }
  }, [registerToastHost])

  const close = () => onClose()
  const onKeyDown = (event: KeyboardEvent<HTMLDialogElement>) => {
    if (event.key !== 'Tab') return
    const items = Array.from(event.currentTarget.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR))
      .filter((element) => element.getClientRects().length > 0)
    const target = trapFocusTarget(items, document.activeElement, event.shiftKey)
    if (!target) return
    event.preventDefault()
    target.focus()
  }

  return (
    <dialog
      ref={dialogRef}
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={description ? descriptionId : undefined}
      className={`mt-modal m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] ${SIZE_CLASS[size]} overflow-hidden rounded-2xl border border-[var(--line-strong)] bg-[var(--panel)] p-0 text-[var(--ink)] shadow-2xl backdrop:bg-black/55 backdrop:backdrop-blur-xs`}
      onCancel={cancelHandler(close)}
      // 浏览器若绕过 cancel 直接关闭了 dialog（例如 form method=dialog），同步回 React 状态。
      // close 事件是异步派发的：StrictMode 下 effect 先清理再重挂，清理时那次 close() 的事件
      // 会在重新 showModal() 之后才到达，此时 dialog 仍是打开的，必须忽略。
      onClose={(event) => { if (mounted.current && !event.currentTarget.open) close() }}
      onMouseDown={(event) => { if (dismissOnBackdrop && isBackdropEvent(event)) close() }}
      onKeyDown={onKeyDown}
    >
      <div className="mt-modal-panel flex max-h-[inherit] flex-col">
        <div className="mt-modal-header flex shrink-0 items-start justify-between gap-3 border-b border-[var(--line)] bg-[var(--bg-subtle)] px-5 py-3.5">
          <div className="flex min-w-0 items-center gap-2.5">
            {icon && <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]" aria-hidden="true">{icon}</span>}
            <div className="min-w-0">
              <h2 id={titleId} className="m-0 text-sm font-semibold text-[var(--ink)]">{title}</h2>
              {description && <p id={descriptionId} className="mt-0.5 mb-0 text-xs text-[var(--ink-2)]">{description}</p>}
            </div>
          </div>
          <button type="button" className="mt-modal-close flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--ink-3)] hover:bg-[var(--panel-2)] hover:text-[var(--ink)]" aria-label={closeLabel} onClick={close}>
            <X className="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
        <div className={`mt-modal-body min-h-0 flex-1 px-5 py-4 ${scrollBody ? 'overflow-y-auto' : 'flex flex-col'} ${bodyClassName}`}>{children}</div>
        {footer && <div className="mt-modal-footer flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-[var(--line)] px-5 py-3">{footer}</div>}
      </div>
    </dialog>
  )
}
