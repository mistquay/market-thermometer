import { useState } from 'react'
import { CircleHelp } from 'lucide-react'
import type { HelpEntry, PageHelpEntry, Shortcut } from '../help/registry'
import { HelpCard } from './HelpTip'
import { useHelpRegistry } from './helpLoader'
import { Modal } from './Modal'
import { cx } from './stateViewsModel'

/** 快捷键列表：每行“说明 …… 按键”。 */
export function ShortcutList({ items }: { items: Shortcut[] }) {
  return (
    <ul className="shortcut-list">
      {items.map((item) => (
        <li key={item.keys.join('+') + item.desc}>
          <span>{item.desc}</span>
          <span className="shortcut-keys">{item.keys.map((key) => <kbd key={key} className="kbd">{key}</kbd>)}</span>
        </li>
      ))}
    </ul>
  )
}

/** “这页怎么用”的正文：怎么用（步骤）· 这页的每一块（帮助卡片）· 这一页的快捷键。 */
export function PageHelpContent({ page, blocks }: { page: PageHelpEntry; blocks: { key: string; entry: HelpEntry }[] }) {
  return (
    <div className="page-help">
      <h3 className="mt-0">怎么用</h3>
      <ol>{page.steps.map((step) => <li key={step}>{step}</li>)}</ol>
      {blocks.length > 0 && <>
        <h3>这页的每一块</h3>
        {blocks.map(({ key, entry }) => <HelpCard key={key} entry={entry} />)}
      </>}
      {page.shortcuts && page.shortcuts.length > 0 && <>
        <h3>这一页的快捷键</h3>
        <ShortcutList items={page.shortcuts} />
      </>}
    </div>
  )
}

export type PageHelpProps = {
  /** 页面键（navigationModel 的 PAGE_META.path，例如 overview、quote、news）。 */
  page: string
  label?: string
  defaultOpen?: boolean
  className?: string
}

/**
 * 页面标题旁的“这页怎么用”（v4 方案第 9 节②）：按钮打开一个说明弹窗，写这一页用来做什么、怎么用、每一块是什么。
 * 内容与面板的 ⓘ 同出一个注册表，第一次打开时才加载。
 */
export function PageHelp({ page, label = '这页怎么用', defaultOpen = false, className }: PageHelpProps) {
  const [open, setOpen] = useState(defaultOpen)
  const [registry, failed] = useHelpRegistry(open)
  const entry = registry?.pageHelpFor(page)
  const blocks = entry ? entry.blocks.flatMap((key) => { const item = registry?.helpFor(key); return item ? [{ key, entry: item }] : [] }) : []
  return (
    <>
      <button type="button" className={cx('btn btn-ghost h-7 px-2 text-xs', className)} data-page-help={page} aria-haspopup="dialog" onClick={() => setOpen(true)}>
        <CircleHelp size={14} aria-hidden="true" />{label}
      </button>
      {open && (
        <Modal title={entry ? `${entry.title} · 这页怎么用` : label} description={entry?.summary} icon={<CircleHelp size={18} aria-hidden="true" />} size="xl" onClose={() => setOpen(false)}>
          {failed
            ? <p className="m-0 text-sm text-[var(--ink-2)]">帮助内容没有加载出来，请刷新页面后再试。</p>
            : !registry
              ? <p className="m-0 text-sm text-[var(--ink-2)]">正在加载说明…</p>
              : entry
                ? <PageHelpContent page={entry} blocks={blocks} />
                : <p className="m-0 text-sm text-[var(--ink-2)]">这一页暂时还没有说明。按 ? 可以查看通用快捷键。</p>}
        </Modal>
      )}
    </>
  )
}
