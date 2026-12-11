import { useEffect, useState } from 'react'
import { Keyboard } from 'lucide-react'
import { isHelpHotkey } from './controlsModel'
import { useHelpRegistry } from './helpLoader'
import { Modal } from './Modal'
import { PageHelpContent, ShortcutList } from './PageHelp'

function isEditable(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  return target.isContentEditable || target.closest('input, textarea, select, [contenteditable="true"], [role="textbox"], [role="combobox"]') !== null
}

/** 全局 ? 键：在页面空白处按 ? 时回调（输入框里、组合键、已有弹窗时不响应）。外壳可以只挂这个钩子，按需懒加载面板。 */
export function useHelpHotkey(onOpen: () => void, enabled = true) {
  useEffect(() => {
    if (!enabled) return
    const onKey = (event: KeyboardEvent) => {
      const hit = isHelpHotkey({
        key: event.key, ctrlKey: event.ctrlKey, metaKey: event.metaKey, altKey: event.altKey, isComposing: event.isComposing, defaultPrevented: event.defaultPrevented,
        editable: isEditable(event.target) || isEditable(document.activeElement),
        dialogOpen: document.querySelector('dialog[open], [role="dialog"], [role="alertdialog"], [aria-modal="true"]') !== null,
      })
      if (!hit) return
      event.preventDefault()
      onOpen()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onOpen, enabled])
}

/** 快捷键与帮助面板本体：全局快捷键、这一页的快捷键与“这页怎么用”。 */
export function ShortcutsHelpDialog({ page, onClose }: { page?: string; onClose: () => void }) {
  const [registry, failed] = useHelpRegistry(true)
  const entry = registry?.pageHelpFor(page)
  const blocks = entry ? entry.blocks.flatMap((key) => { const item = registry?.helpFor(key); return item ? [{ key, entry: item }] : [] }) : []
  return (
    <Modal title="快捷键与帮助" description="在页面空白处按 ? 随时打开这里" icon={<Keyboard size={18} aria-hidden="true" />} size="xl" onClose={onClose}>
      {failed
        ? <p className="m-0 text-sm text-[var(--ink-2)]">帮助内容没有加载出来，请刷新页面后再试。</p>
        : !registry
          ? <p className="m-0 text-sm text-[var(--ink-2)]">正在加载…</p>
          : <div className="page-help">
            <h3 className="mt-0">任何页面</h3>
            <ShortcutList items={registry.GLOBAL_SHORTCUTS} />
            {entry && <>
              <h3>这一页：{entry.title}</h3>
              <p className="m-0 text-sm text-[var(--ink-2)]">{entry.summary}</p>
              <PageHelpContent page={entry} blocks={blocks} />
            </>}
          </div>}
    </Modal>
  )
}

export type ShortcutsHelpProps = {
  /** 当前页面键（navigationModel 的 PAGE_META.path），用于显示“这一页”的快捷键与说明。 */
  page?: string
  defaultOpen?: boolean
}

/**
 * ? 快捷键与帮助面板（v4 方案第 9 节④）：自带全局 ? 键监听，挂在外壳上即可。
 * 外壳想把面板做成懒加载时，改用 useHelpHotkey + lazy(ShortcutsHelpDialog)。
 */
export function ShortcutsHelp({ page, defaultOpen = false }: ShortcutsHelpProps) {
  const [open, setOpen] = useState(defaultOpen)
  useHelpHotkey(() => setOpen(true), !open)
  return open ? <ShortcutsHelpDialog page={page} onClose={() => setOpen(false)} /> : null
}
