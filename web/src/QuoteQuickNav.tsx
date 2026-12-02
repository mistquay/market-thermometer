import { quoteHash, type RecentSec } from './quoteTargets'

type Group = { key: string; label: string; items: RecentSec[] }
export default function QuoteQuickNav({ groups, activeKey, target, onGroupChange }: { groups: Group[]; activeKey: string; target: { kind: string; code: string } | null; onGroupChange: (key: string) => void }) {
  const activeGroup = groups.find((group) => group.key === activeKey) ?? groups[0]
  if (!activeGroup) return null
  return (
      <nav aria-label="快速切换证券" className="quote-quick-nav flex h-10 min-w-0 items-center gap-1.5 overflow-x-auto whitespace-nowrap rounded-lg border border-[var(--line)] bg-[var(--panel)] px-2">
        {groups.map((group) => (
          <button type="button" key={group.key} aria-pressed={activeGroup === group} onClick={() => onGroupChange(group.key)}
            className={`h-7 shrink-0 rounded-md px-2 text-xs ${activeGroup === group ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]' : 'text-[var(--ink-2)] hover:bg-[var(--panel-2)]'}`}>
            {group.label}
          </button>
        ))}
        <span aria-hidden className="mx-0.5 h-4 w-px shrink-0 bg-[var(--line)]" />
        {activeGroup.items.map((item) => {
          const active = target?.code === item.code && target.kind === item.kind
          return <a key={`${item.kind}:${item.code}`} href={quoteHash(item)} aria-current={active ? 'true' : undefined}
            className={`flex h-7 shrink-0 items-center gap-1.5 rounded-full border px-2.5 text-xs no-underline ${active ? 'border-[var(--accent)] text-[var(--accent)]' : 'border-[var(--line)] text-[var(--ink-2)] hover:border-[var(--accent)]'}`}>
            <span className="tabular-nums">{item.code}</span>
            {item.name && item.name !== item.code && <span>{item.name}</span>}
          </a>
        })}
      </nav>
  )
}
