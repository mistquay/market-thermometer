// WP-10：共享 Modal 的纯逻辑（不依赖 DOM 实现，便于 node --test 直接测）。
// Modal.tsx 只负责把这些函数接到原生 <dialog> 上。

/** 弹窗内可经 Tab 到达的元素。disabled、tabindex=-1 与隐藏输入框不计入。 */
export const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  'summary',
  '[contenteditable="true"]',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

export type DialogLike = { open: boolean; showModal(): void; close(): void }
type FocusTarget = { focus(options?: { preventScroll?: boolean }): void; isConnected?: boolean }

const isFocusTarget = (value: unknown): value is FocusTarget =>
  typeof value === 'object' && value !== null && typeof (value as FocusTarget).focus === 'function'

/** 把焦点还给打开弹窗前的元素；元素已被移出文档时不动焦点。 */
export function restoreFocus(target: unknown) {
  if (!isFocusTarget(target) || target.isConnected === false) return
  target.focus({ preventScroll: true })
}

/**
 * 以模态方式打开 dialog，并记住打开前的焦点元素。
 * 返回的清理函数关闭 dialog 并把焦点还给触发元素（React effect 的 cleanup 直接用它）。
 */
export function openModal(dialog: DialogLike, previousFocus: unknown): () => void {
  if (!dialog.open) dialog.showModal()
  return () => {
    if (dialog.open) dialog.close()
    restoreFocus(previousFocus)
  }
}

/**
 * Tab 焦点陷阱：在首尾元素之间循环。
 * 返回需要手动聚焦的元素；返回 null 表示交给浏览器默认处理。
 * 焦点不在列表里（例如落在 dialog 本身）时，Tab 进第一个、Shift+Tab 进最后一个。
 */
export function trapFocusTarget<T>(items: readonly T[], active: unknown, shiftKey: boolean): T | null {
  if (items.length === 0) return null
  const index = items.indexOf(active as T)
  const last = items.length - 1
  if (index === -1) return shiftKey ? items[last] : items[0]
  if (shiftKey && index === 0) return items[last]
  if (!shiftKey && index === last) return items[0]
  return null
}

/**
 * Esc 触发 dialog 的 cancel 事件：阻止浏览器自行关闭，交给调用方卸载弹窗，
 * 这样 React 状态与 dialog 的打开状态始终一致，关闭后的焦点归还也走同一条路径。
 */
export function cancelHandler(onClose: () => void) {
  return (event: { preventDefault(): void }) => {
    event.preventDefault()
    onClose()
  }
}

/** 只有按在遮罩（dialog 元素自身，而非内容面板）上才算点击外部。 */
export function isBackdropEvent(event: { target: unknown; currentTarget: unknown }) {
  return event.target === event.currentTarget
}
