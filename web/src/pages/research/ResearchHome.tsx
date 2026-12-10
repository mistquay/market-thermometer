import { useState } from 'react'
import { ArrowRight, PowerOff } from 'lucide-react'
import { useToast } from '../../ui/Feedback'
import { ErrorState, SpinnerBlock } from '../../ui/StateViews'
import { useUIModules } from '../../hooks/useUIModules'
import { pageHref } from '../../navigationModel'
import { BENEFIT_LABEL, researchGroups, researchSummary, type ResearchCard, type ResearchGroup } from './researchHomeModel'

const MODULE_SETTINGS_HREF = pageHref('settings', { tab: 'account' })

/**
 * V16：研究区首页（#/research，方案第 5、6 节）。日常决策在“今日”，这里收纳深挖与验证用的研究工具：
 * 估值与历史、温度计实验室、因子研究、多策略母组合、AI 工作台、研究笔记，以及默认关闭的全球市场（加密、Polymarket，决策 D2）。
 * 模块关闭的工具不隐藏，卡片上直接“启用”。
 */
export default function ResearchHome() {
  const { modules, error, reload, save } = useUIModules()
  const toast = useToast()
  const [busy, setBusy] = useState('')

  const enable = async (card: ResearchCard) => {
    if (!card.disabledModule) return
    setBusy(card.disabledModule)
    try {
      await save({ [card.disabledModule]: true })
      toast.success(`已启用「${card.label}」，不用时可在系统设置 → 账户 → 功能模块里关闭`)
    } catch (e) {
      toast.error(`启用失败：${e instanceof Error ? e.message : String(e)}`)
    } finally {
      setBusy('')
    }
  }

  if (error && !modules) {
    return <div className="page"><ErrorState title="读取功能模块设置失败" error={error} onRetry={reload} /></div>
  }
  if (!modules) return <SpinnerBlock className="min-h-[260px]" label="正在读取功能模块设置" />

  const groups = researchGroups(modules)
  // 两列：左“估值与周期 + 模型与验证”，右“AI 与笔记 + 全球市场”，高度大致相当。
  const columns = [groups.filter((group) => group.key === 'valuation' || group.key === 'model'), groups.filter((group) => group.key === 'tools' || group.key === 'global')]

  return (
    <div className="page" data-ux-block="research-home">
      <div className="page-head">
        <div>
          <h1 className="m-0">研究</h1>
          <p className="sub mt-1">
            <span data-ux-block="research-summary">{researchSummary(modules)}</span>
            {' '}日常看盘和仓位建议在「今日」；这里放需要深挖、验证的工具。
          </p>
        </div>
        <a className="btn btn-ghost no-underline" href={MODULE_SETTINGS_HREF} title="系统设置 → 账户 → 功能模块">管理功能模块</a>
      </div>

      <div className="grid gap-4 lg:grid-cols-2 lg:items-start">
        {columns.map((column, index) => (
          <div key={index} className="flex min-w-0 flex-col gap-4">
            {column.map((group) => <GroupPanel key={group.key} group={group} busy={busy} onEnable={enable} />)}
          </div>
        ))}
      </div>
    </div>
  )
}

function GroupPanel({ group, busy, onEnable }: { group: ResearchGroup; busy: string; onEnable: (card: ResearchCard) => void }) {
  return (
    <section className="panel overflow-hidden" aria-label={group.title} data-ux-block={group.key === 'global' ? 'global-markets' : 'research-group'} data-group={group.key}>
      <div className="panel-head border-b border-[var(--line)]">
        <strong>{group.title}</strong>
        <span className="muted text-xs">{group.cards.length} 个工具</span>
      </div>
      <p className="m-0 border-b border-[var(--line)] bg-[var(--panel-2)] px-4 py-1.5 text-xs text-[var(--ink-2)]">{group.lead}</p>
      <ul className="m-0 list-none p-0">
        {group.cards.map((card) => (
          <li key={card.path} className="border-b border-[var(--line)] last:border-b-0" data-ux-block="research-card" data-path={card.path}>
            {card.disabledModule ? <DisabledCard card={card} busy={busy === card.disabledModule} onEnable={() => onEnable(card)} /> : <EnabledCard card={card} />}
          </li>
        ))}
      </ul>
    </section>
  )
}

function CardBody({ card }: { card: ResearchCard }) {
  return (
    <div className="min-w-0 flex-1">
      <div className="flex flex-wrap items-center gap-2">
        <strong className="text-[13px] font-semibold text-[var(--ink)]">{card.label}</strong>
        <span className="tag tag-muted" title="这个工具帮你做成哪件事">帮你{BENEFIT_LABEL[card.benefit]}</span>
        {card.disabledModule && <span className="tag tag-warn">未启用</span>}
      </div>
      <p className="m-0 mt-1 text-xs leading-relaxed text-[var(--ink-2)]">{card.desc}</p>
      {card.term && (
        <p className="m-0 mt-1 text-[11px] leading-relaxed text-[var(--ink-3)]">
          <span className="font-medium text-[var(--ink-2)]">{card.term.name}</span>：{card.term.plain}
        </p>
      )}
    </div>
  )
}

function EnabledCard({ card }: { card: ResearchCard }) {
  return (
    <a href={pageHref(card.path)} className="group flex items-start gap-3 px-4 py-3 text-[var(--ink)] no-underline hover:bg-[var(--panel-2)]">
      <CardBody card={card} />
      <span className="flex shrink-0 items-center gap-1 pt-0.5 text-xs text-[var(--accent)]">
        打开<ArrowRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5 motion-reduce:transition-none" aria-hidden />
      </span>
    </a>
  )
}

function DisabledCard({ card, busy, onEnable }: { card: ResearchCard; busy: boolean; onEnable: () => void }) {
  return (
    <div className="flex flex-wrap items-start gap-3 px-4 py-3">
      <CardBody card={card} />
      <div className="flex shrink-0 flex-col items-end gap-1">
        <button type="button" className="btn h-7 px-2.5 text-xs" disabled={busy} onClick={onEnable} data-ux-block="module-enable">
          <PowerOff className="h-3.5 w-3.5" aria-hidden />
          {busy ? '正在启用…' : card.enableLabel ?? '启用'}
        </button>
        {card.pluginHint && <span className="max-w-[220px] text-right text-[11px] text-[var(--ink-3)]">{card.pluginHint}</span>}
      </div>
    </div>
  )
}
