import { useState } from 'react'
import type { MyDay, MyDayRowV4 } from '../../api/types'
import { pageHref } from '../../navigationModel'
import { quoteHash } from '../../quoteTargets'
import { HelpTip } from '../../ui/HelpTip'
import { SecName } from '../../ui/SecName'
import { hashHref } from '../../ui/stateViewsModel'
import { ErrorState, LoadingState } from '../../ui/StateViews'
import { REASON_TONE_CLASS, clockText, filterRows, isFlagged, myDayConclusion, pctText, positionGap, priceText, rowSummary, signedMoney, moneyText, toneOf } from './todayModel'

type Filter = 'all' | 'hold' | 'watch'

/**
 * 我的今天（方案 7.1 第 2 行左）：顶部三个数（持仓今日盈亏、持仓市值、股票仓位与建议仓位的差距）、一句结论、
 * 有情况的股票每只一行（严重度色条、名称 代码、现价、涨跌、原因标签），按严重程度排序；没有情况的只计数。
 */
export function MyDayPanel({ data, error, onRetry, suggested, today }: {
  data: MyDay | null
  error: string
  onRetry: () => void
  /** 建议仓位（0–1）；估值缺失、给不出仓位时为 null。 */
  suggested: number | null
  today: string
}) {
  const [filter, setFilter] = useState<Filter>('all')
  const rows = data ? filterRows(data.rows, filter) : []
  const flagged = rows.filter(isFlagged)
  const quiet = rows.length - flagged.length
  const h = data?.holdings
  const gap = positionGap(h?.stockWeight, suggested)
  const counts = data?.counts ?? {}
  const sourceNotes = Object.values(data?.sources ?? {}).filter((s) => s && !s.available && s.reason).map((s) => s!.reason)
  return (
    <section className="panel" aria-label="我的今天" data-ux-block="my-day">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold">我的今天</h2>
        <HelpTip helpKey="my-day" label="我的今天" />
        {data && (counts.mine ?? 0) > 0 && <span className="muted text-xs">自选 {counts.watch ?? 0} · 持仓 {counts.hold ?? 0}</span>}
        <div className="ml-auto seg" role="group" aria-label="筛选">
          {([['all', '全部'], ['hold', '持仓'], ['watch', '自选']] as const).map(([key, label]) => {
            const n = data ? filterRows(data.rows, key).filter(isFlagged).length : 0
            return <button key={key} type="button" aria-pressed={filter === key} onClick={() => setFilter(key)}>{label}{data && (counts.mine ?? 0) > 0 ? ` ${n}` : ''}</button>
          })}
        </div>
      </div>
      <div className="myday-kpis">
        <div title="模拟盘持仓按昨收到现价的变动计算">
          <div className="k">持仓今日盈亏</div>
          {h?.available && h.count > 0 && h.dayPnL != null
            ? <div className={`v ${toneOf(h.dayPnL)}`}>{signedMoney(h.dayPnL)}{h.dayPnLPct != null && <span className="xs"> {pctText(h.dayPnLPct)}</span>}</div>
            : <div className="v text-xs font-normal text-[var(--ink-3)]">{h?.note || '读取中…'}</div>}
        </div>
        <div>
          <div className="k">持仓市值{h?.count ? ` · ${h.count} 只` : ''}</div>
          {h?.available && h.count > 0 && h.value != null ? <div className="v">{moneyText(h.value)}</div> : <div className="v text-xs font-normal text-[var(--ink-3)]">{h ? (h.accounts ? "模拟盘空仓" : "没有模拟盘账户") : ""}</div>}
        </div>
        <div title="模拟盘股票市值 ÷ 账户总资产，和首页建议仓位对比">
          <div className="k">股票仓位 / 建议</div>
          {h?.stockWeight != null
            ? <div className="v" title={gap.text || undefined}>{Math.round(h.stockWeight * 100)}%{suggested != null && <span className="xs text-[var(--ink-3)]"> / {Math.round(suggested * 100)}%</span>}{gap.short && <span className={`xs block ${gap.warn ? 'text-[var(--warn)]' : 'text-[var(--ink-2)]'}`}>{gap.short}</span>}</div>
            : <div className="v text-xs font-normal text-[var(--ink-3)]">{suggested != null ? `建议 ${Math.round(suggested * 100)}%，开模拟盘后对比` : '建议仓位暂时给不出'}</div>}
        </div>
      </div>
      {error && !data ? <div className="p-3"><ErrorState title="我的今天加载失败" error={error} onRetry={onRetry} /></div>
        : !data ? <LoadingState inline label="正在汇总自选和持仓…" className="px-4 py-5" />
          : <>
            <p className="today-concl" role="status">{myDayConclusion(data, filter)}</p>
            {(counts.mine ?? 0) === 0 ? <div className="flex flex-wrap gap-2 p-3 text-xs">
              <a className="btn btn-primary no-underline" href={pageHref('screener')}>从选股方案挑股票 →</a>
              <a className="btn no-underline" href={pageHref('quote')}>去看盘页加自选</a>
            </div> : <ul className="myday-list">{flagged.map((row) => <MyDayItem key={`${row.kind}:${row.code}`} row={row} />)}</ul>}
            <div className="myday-foot">
              {quiet > 0 && <>另有 {quiet} 只今天没什么情况 · </>}数据截至 <span className="mono">{clockText(data.asOf, today)}</span>
              {sourceNotes.length > 0 && <> · {sourceNotes.join('；')}</>}
            </div>
          </>}
    </section>
  )
}

function MyDayItem({ row }: { row: MyDayRowV4 }) {
  const tone = toneOf(row.pct)
  const why = rowSummary(row)
  // 有一句原因时标签只留前两个、不带异动细节（细节都在下面那句里），行不至于太高。
  const reasons = row.reasons.slice(0, why ? 2 : 3)
  return (
    <li>
      <span className={`sev s${Math.min(3, row.sev)}`} aria-label={row.sev >= 3 ? '需要马上看' : row.sev >= 2 ? '需要看' : '留意'} />
      <div className="min-w-0">
        <SecName code={row.code} name={row.name} href={quoteHash({ kind: row.kind, code: row.code })} />
        <div className="text-[11px] text-[var(--ink-3)]">{row.group === 'hold' ? '持仓' : '自选'}{row.dayPnL != null && row.group === 'hold' ? ` · 今日 ${signedMoney(row.dayPnL)}` : ''}</div>
      </div>
      <span className={`num mono font-semibold ${tone}`}>{priceText(row.price) || <span className="text-[var(--ink-3)] font-normal" title="暂时取不到报价">无报价</span>}</span>
      <span className={`num mono ${tone}`}>{pctText(row.pct)}</span>
      <div className="reasons" title={row.reasons.map((r) => [r.time, r.text, r.detail].filter(Boolean).join(' ')).join('；')}>
        {reasons.map((r, i) => r.href
          ? <a key={i} className={`tag ${REASON_TONE_CLASS[r.tone] ?? 'tag-muted'} no-underline`} href={hashHref(r.href)}>{r.text}</a>
          : <span key={i} className={`tag ${REASON_TONE_CLASS[r.tone] ?? 'tag-muted'}`}>{r.text}{r.detail && r.kind === 'unusual' && !why ? ` · ${r.detail}` : ''}</span>)}
        {row.reasons.length > reasons.length && <span className="tag tag-muted">+{row.reasons.length - reasons.length}</span>}
      </div>
      {why && <p className="myday-why" title="规则合成：原因标签就是依据">{why}</p>}
    </li>
  )
}
