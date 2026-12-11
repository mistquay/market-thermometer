import type { CloudScopeKey, CloudScopeView, CloudSizeKey, MarketCloud } from '../../api/types'
import { AIInsightCard } from '../../ui/AIInsight'
import { HelpTip } from '../../ui/HelpTip'
import { Segmented } from '../../ui/Segmented'
import {
  SIZE_LABEL, SIZE_ORDER, amountCompareText, countText, leaders, moneyText, pctText, refreshText, scopeChange, scopeUnavailableText, sizeNote, toneOf,
  type CloudData,
} from './cloudModel'

// v4 P6 云图左栏（方案 7.1）：最近刷新、范围列表（带涨跌，取不到成分的范围灰显并写原因）、面积口径、涨平跌、成交额与较昨日同时、
// 领涨 / 领跌 / 成交最大（S11：10 秒答出钱往哪去）、云图一句话（P2 AIInsight，没配模型时是规则摘要）。

export type CloudSidebarProps = {
  data: MarketCloud | null
  decoded: CloudData | null
  scope: CloudScopeKey
  size: CloudSizeKey
  indexPct: Map<string, { pct: number; name: string }>
  onScope: (scope: CloudScopeKey) => void
  onSize: (size: CloudSizeKey) => void
  onZoom: (group: string) => void
}

function ScopeRow({ view, active, indexPct, onPick }: { view: CloudScopeView; active: boolean; indexPct: CloudSidebarProps['indexPct']; onPick: () => void }) {
  const change = scopeChange(view, indexPct)
  const reason = scopeUnavailableText(view)
  const title = view.available
    ? `${view.name}：${view.count.toLocaleString('zh-CN')} 只${change.basis ? ` · 涨跌口径：${change.basis}` : ''}${view.reason ? `（${view.reason}）` : ''}`
    : reason
  return (
    <li>
      <button type="button" className={`cloud-scope ${active ? 'is-on' : ''} ${view.available ? '' : 'is-off'}`} aria-pressed={active} title={title} onClick={onPick}>
        <span className="truncate">{view.name}</span>
        <span className={`mono ${toneOf(change.pct)}`}>
          {change.pct == null ? (view.available ? '—' : '暂不可用') : `${change.basis === '成分按流通市值加权' ? '≈' : ''}${pctText(change.pct)}`}
        </span>
      </button>
      {active && !view.available && <p className="cloud-scope-why" role="note">{reason}</p>}
    </li>
  )
}

export function CloudSidebar({ data, decoded, scope, size, indexPct, onScope, onSize, onZoom }: CloudSidebarProps) {
  const summary = data?.summary
  const cmp = data?.scope === 'all' ? amountCompareText(summary?.amountCompare) : { text: '较昨日同时：只有全市场口径，切到“A股全图”可看', tone: '' as const }
  const lead = decoded ? leaders(decoded, 2) : null
  const note = decoded ? sizeNote(decoded) : ''
  const refresh = refreshText(data)
  return (
    <aside className="cloud-side" data-ux-block="cloud-sidebar" aria-label="云图左栏：范围、面积口径与汇总">
      <div className="cloud-side-head">
        <span className="text-[11px] text-[var(--ink-3)]" role="status">{refresh || (data?.scanning ? '正在扫描全市场，约 1 分钟' : '最近刷新 —')}</span>
        <HelpTip helpKey="cloud-sidebar" label="云图左栏" className="ml-auto" />
      </div>
      <ul className="cloud-scopes" aria-label="范围（[ 和 ] 切换）">
        {(data?.scopes ?? []).map((view) => (
          <ScopeRow key={view.key} view={view} active={view.key === scope} indexPct={indexPct} onPick={() => onScope(view.key)} />
        ))}
      </ul>
      <div className="cloud-side-block">
        <div className="cloud-side-label">面积（A 切换）</div>
        <Segmented size="sm" aria-label="面积口径" value={size} onChange={onSize}
          options={SIZE_ORDER.map((key) => ({ value: key, label: SIZE_LABEL[key] }))} />
        {note && <p className="cloud-side-note">{note}</p>}
      </div>
      {summary && (
        <div className="cloud-side-block cloud-breadth" aria-label="涨平跌与成交额">
          <div className="cloud-breadth-row">
            <span className="up">涨 <b className="mono">{countText(summary.up)}</b></span>
            <span>平 <b className="mono">{countText(summary.flat)}</b></span>
            <span className="down">跌 <b className="mono">{countText(summary.down)}</b></span>
          </div>
          {summary.halted > 0 && <div className="cloud-side-note">停牌或未成交 {countText(summary.halted)} 只（灰色格）</div>}
          <div className="mt-1.5"><span className="text-[var(--ink-3)]">成交额 </span><b className="mono">{moneyText(summary.amount)}</b></div>
          <div className={`text-[12px] ${cmp.tone}`}>{cmp.text}</div>
        </div>
      )}
      {lead && (lead.up.length > 0 || lead.down.length > 0 || lead.busiest.length > 0) && (
        <div className="cloud-side-block cloud-leaders" data-ux-block="cloud-leaders">
          {lead.up.length > 0 && (
            <p><span className="text-[var(--ink-3)]">领涨 </span>{lead.up.map((g, i) => (
              <span key={g.code}>{i > 0 && '、'}<button type="button" className="cloud-link" onClick={() => onZoom(g.code)}>{g.name}</button> <span className="mono up">{g.est ? '≈' : ''}{pctText(g.pct)}</span></span>
            ))}</p>
          )}
          {lead.down.length > 0 && (
            <p><span className="text-[var(--ink-3)]">领跌 </span>{lead.down.map((g, i) => (
              <span key={g.code}>{i > 0 && '、'}<button type="button" className="cloud-link" onClick={() => onZoom(g.code)}>{g.name}</button> <span className="mono down">{g.est ? '≈' : ''}{pctText(g.pct)}</span></span>
            ))}</p>
          )}
          {lead.busiest.length > 0 && (
            <p><span className="text-[var(--ink-3)]">成交最大 </span>{lead.busiest.map((s, i) => (
              <span key={s.code}>{i > 0 && '、'}{s.name} <span className="mono">{moneyText(s.amount)}</span> <span className={`mono ${toneOf(s.pct)}`}>{pctText(s.pct)}</span></span>
            ))}</p>
          )}
        </div>
      )}
      <AIInsightCard kind="cloud_brief" subject="cn" title="云图一句话" className="cloud-side-ai" />
    </aside>
  )
}
