import { Wallet } from 'lucide-react'
import type { DataHealth, DataHealthDomain, Overview, TrackRecord } from '../../api/types'
import { groupDomains, coverageText, domainReason, healthSummary, HEALTH_STATUS_TEXT } from '../../dataHealthModel'
import { pageHref } from '../../navigationModel'
import { TIER_COLOR, TIER_SHORT, VALUATION_ANCHORS, valuationWindowLabel, zoneOf } from '../../temperature'
import { InsufficientState, LoadingState } from '../../ui/StateViews'
import { HelpTip } from '../../ui/HelpTip'
import { Term } from '../../ui/Term'
import { TrackRecordChip, TrackRecordChipView } from '../../ui/TrackRecordChip'
import { positionRuleNote } from '../../ui/trackRecordModel'
import { Sparkline } from './Sparkline'
import { blockedRemedy, temperatureDimsNote, temperatureFallback, temperatureMissingDims } from './todayModel'

/**
 * 仓位建议（方案 7.1 第 2 行右、2.4 节）：一个结论数字 + 估值档，紧挨着战绩条（回测与上线分开，跑输基线用黄色写出来）。
 * 估值缺失时不给仓位（不按“合理”档冒充 50%），写清缺什么、一键补齐。
 */
export function PositionPanel({ data, error, onFix, fixBusy, fixMessage, track }: {
  data: Overview | undefined
  /** v4 P8：首页 bundle 里已取到的仓位战绩（有就直接画，不再单独请求）。 */
  track?: TrackRecord
  error: string
  onFix: () => void
  fixBusy: boolean
  fixMessage: string
}) {
  const d = data?.last
  const tempFallback = d && d.tS == null ? temperatureFallback(data?.prev, data?.temperatureBlocked) : null
  const pos = data?.position
  const p = data?.params
  const mode = p?.valuationMode ?? 'erp'
  const zone = d ? zoneOf(d.tS) : null
  const pct = pos ? Math.round(pos.weight * 100) : null
  const base = pos ? Math.round(pos.base * 100) : 0
  const overlay = pos ? Math.round(pos.overlay * 100) : 0
  const ruleNote = positionRuleNote(pos?.rule)
  // 空库初期缺全市场日线时广度算不出，温度按其余三维算：注明，不让人以为四维都在。
  const dimsNote = temperatureDimsNote(temperatureMissingDims(d, p?.weights))
  const win = valuationWindowLabel(Number(p?.valuationWindow ?? 2520))
  const erpSeries = (data?.recent ?? []).slice(-60).map((r) => (r.erp == null ? Number.NaN : r.erp * 100))
  const basis = d && d.v != null && mode === 'erp' && d.erp != null
    ? `${(d.erp * 100).toFixed(2)}%，高于${win} ${Math.round(100 - d.v)}% 的时间（越高越便宜）`
    : d && d.v != null && mode !== 'neutral' ? `${win}${VALUATION_ANCHORS[mode]}` : ''
  return (
    <section className="panel" aria-label="仓位建议" data-ux-block="position">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold"><Term k="positionAdvice">仓位建议</Term></h2>
        <HelpTip helpKey="position" label="仓位建议" />
        <span className="muted text-xs">{data?.index ?? '沪深300'} · 收盘后更新{d?.date ? ` · ${d.date.slice(5)}` : ''}</span>
      </div>
      <div className="px-3 py-2">
        {error && !data ? <p className="muted m-0 text-xs" role="alert">仓位建议加载失败：{error}</p>
          : !data ? <LoadingState inline label="正在读取仓位建议…" />
            : !d ? <p className="muted m-0 text-xs">首次初始化完成核心指标后（通常几分钟）这里给出仓位建议。</p>
              : pos && pct != null ? <>
                <div className="advice-row">
                  <span><span className="text-xs text-[var(--ink-2)]">建议仓位 </span><b className="advice-num">{pct}%</b></span>
                  {d.tier && <span className="tag" style={{ color: TIER_COLOR[d.tier], background: `color-mix(in srgb, ${TIER_COLOR[d.tier]} 14%, transparent)` }}>估值{TIER_SHORT[d.tier] ?? d.tier}</span>}
                  {d.tS != null
                    ? <span className="text-xs text-[var(--ink-2)]" title="市场情绪温度：≤20° 冰点，≥80° 过热"><Term k="temperature">温度</Term> {d.tS.toFixed(1)}° {zone?.label ?? ''}{dimsNote && <span className="text-[var(--warn)]" title="温度计有四个维度；缺数的维度不参与，数据补齐后自动按四维重算"> · {dimsNote}</span>}</span>
                    : tempFallback
                      ? <span className="text-xs text-[var(--ink-2)]" title={tempFallback.title}>{tempFallback.text}</span>
                      : <span className="text-xs text-[var(--warn)]" title={data.temperatureBlocked?.reason}>温度暂时算不出（{data.temperatureBlocked?.missing?.length ? `缺${data.temperatureBlocked.missing.join('、')}` : '今日数据未发布'}）</span>}
                </div>
                <div className="alloc" aria-hidden="true">
                  <span style={{ width: `${Math.max(0, Math.min(100, pct))}%`, background: 'var(--accent)' }} />
                </div>
                <div className="text-[11px] text-[var(--ink-2)]">{ruleNote ? `股票 ${pct}% · 现金 ${Math.max(0, 100 - pct)}%（只看估值）` : `底仓 ${base}% · 择时 ${overlay > 0 ? '+' : ''}${overlay}% · 现金 ${Math.max(0, 100 - pct)}%`}</div>
                {basis && <div className="mt-1.5 text-xs"><span className="text-[var(--ink-3)]">估值依据 </span>{mode === 'erp' && d.erp != null ? <><Term k="erp">股债利差</Term> {basis}</> : <Term k="valuationPct">{basis}</Term>}</div>}
                <Sparkline points={erpSeries} tone="accent" label="近 60 个交易日股债利差" />
                <div className="mt-1.5">{track ? <TrackRecordChipView data={track} /> : <TrackRecordChip kind="position" />}</div>
                {ruleNote && <p className="m-0 mt-1 text-[11px] leading-snug text-[var(--ink-2)]" data-ux-block="position-rule">{ruleNote}</p>}
                <div className="mt-2 flex flex-wrap gap-2">
                  <a className="btn h-7 no-underline" href={pageHref('valuation')} title="估值雷达、温度计四维、算法推导">为什么是 {pct}%？</a>
                  <a className="btn btn-primary h-7 no-underline" href={pageHref('sim', { action: 'rebalance' })} data-ux-block="rebalance" title="按这个建议仓位测算模拟盘调仓清单，预览确认后才下单（经风控）"><Wallet size={13} />按此调模拟盘 →</a>
                  <a className="btn btn-ghost h-7 no-underline" href="#/strategy">看各信号战绩</a>
                </div>
              </> : <div className="grid gap-1.5">
                <InsufficientState compact title="仓位建议暂不给出"
                  missing={data.positionBlocked?.reason ?? '估值输入不全，估值档还没算出来'}
                  impact="仓位建议（不会按“合理”档冒充 50%）"
                  remedy={blockedRemedy(data.positionBlocked)}
                  eta={data.positionBlocked?.fix.estimate}
                  action={{ label: fixBusy ? '正在开始…' : data.positionBlocked?.fix.label ?? '补齐核心指标', onClick: onFix, disabled: fixBusy }} />
                {d.tS != null && <p className="m-0 text-xs text-[var(--ink-2)]">温度 {d.tS.toFixed(1)}° {zone?.label ?? ''}（只作参考）</p>}
                {fixMessage && <p className="muted m-0 text-xs" role="status">{fixMessage}</p>}
              </div>}
      </div>
    </section>
  )
}

const KEY_DOMAINS = ['stocks.daily', 'securities.names', 'realtime.quotes']

/**
 * 数据状态（V4 遗留的首页一行摘要，方案 7.1 第 2 行右下）：第一行是结论（“数据完整 · 截至 …”或“N 项数据有问题”），
 * 有问题的逐项一行配修复按钮；没问题时列出核心指标、全市场日线、名称、行情四项的覆盖与时间。
 */
export function DataStatusPanel({ health, error, fixing, onFix }: {
  health: DataHealth | null
  error: string
  fixing: string
  onFix: (domain: DataHealthDomain) => void
}) {
  const groups = groupDomains(health?.domains)
  const core = (health?.domains ?? []).filter((d) => d.group === '核心指标')
  const coreOK = core.filter((d) => d.status === 'ok').length
  const keyRows = KEY_DOMAINS.map((key) => health?.domains.find((d) => d.domain === key)).filter((d): d is DataHealthDomain => !!d && d.status !== 'disabled')
  const tone = (d: DataHealthDomain) => (d.syncing ? 'syncing' : d.status === 'ok' ? 'ok' : d.status === 'missing' ? 'missing' : d.status === 'idle' ? 'idle' : 'stale')
  return (
    <section className="panel" aria-label="数据状态" data-ux-block="data-status">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold">数据状态</h2>
        <HelpTip helpKey="data-status" label="数据状态" />
        <span className="muted text-xs">{health ? (groups.problems.length ? `${groups.problems.length} 项需要处理` : health.initializing ? '首次初始化中' : '全部正常') : ''}</span>
        <a className="ml-auto text-xs" href={pageHref('data')}>健康中心 →</a>
      </div>
      <div className="px-3 py-1.5">
        {!health ? <p className="muted m-0 text-xs">{error ? `数据状态读取失败：${error}` : '正在读取数据状态…'}</p> : <>
          <p className="m-0 mb-1 text-xs font-medium" role="status">{healthSummary(health)}</p>
          {groups.problems.slice(0, 3).map((d) => (
            <div key={d.domain} className="health-row" title={d.lastError?.raw || undefined}>
              <span className={`status-dot ${tone(d)}`} aria-hidden="true" />
              <span className="min-w-0 flex-1 truncate"><b>{d.label}</b> {HEALTH_STATUS_TEXT[d.status]}{domainReason(d) ? ` · ${domainReason(d)}` : ''}</span>
              {d.fix && <button type="button" className="btn h-6 px-2 text-[11px]" data-ux-block="health-fix" disabled={!!fixing} onClick={() => onFix(d)}>{fixing === d.domain ? '正在开始…' : '修复'}</button>}
            </div>
          ))}
          {groups.syncing.slice(0, 2).map((d) => (
            <div key={d.domain} className="health-row">
              <span className="status-dot syncing" aria-hidden="true" />
              <span className="min-w-0 flex-1 truncate">{d.label} 正在后台补齐{coverageText(d.coverage) ? ` · ${coverageText(d.coverage)}` : ''}</span>
            </div>
          ))}
          {core.length > 0 && <div className="health-row"><span className={`status-dot ${coreOK === core.length ? 'ok' : 'stale'}`} aria-hidden="true" /><span>核心指标 {coreOK}/{core.length} 正常</span><span className="when">{health.expected}</span></div>}
          {keyRows.filter((d) => !groups.problems.includes(d) && !groups.syncing.includes(d)).map((d) => (
            <div key={d.domain} className="health-row">
              <span className={`status-dot ${tone(d)}`} aria-hidden="true" />
              <span className="min-w-0 flex-1 truncate">{d.label}{coverageText(d.coverage) ? ` ${coverageText(d.coverage)}` : ''}{d.detail ? ` · ${d.detail}` : ''}</span>
              {d.latest && <span className="when">{d.latest.length > 10 ? d.latest.slice(5, 16).replace('T', ' ') : d.latest.slice(5)}</span>}
            </div>
          ))}
        </>}
      </div>
    </section>
  )
}
