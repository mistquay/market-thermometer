import { useCallback, useEffect, useMemo, useState } from 'react'
import { FlaskConical, Play } from 'lucide-react'
import { api } from '../../api'
import type { TrackOverview, TrackOverviewRow } from '../../api/types'
import { pageHref } from '../../navigationModel'
import Signals from '../../Signals'
import { ErrorState, LoadingState } from '../../ui/StateViews'
import {
  emptyRowText, excessCell, GROUP_LABEL, hitCell, maxDDCell, overviewHeadline, positionVerdictText, samplesCell, sortRows, TIER_META, TIER_ORDER,
  type OverviewCell,
} from './trackOverviewModel'

const HORIZONS = [5, 20, 60] as const

const TONE_TEXT: Record<NonNullable<OverviewCell['tone']>, string> = {
  up: 'up', down: 'down', warn: 'text-[var(--warn)]', muted: 'text-[var(--ink-3)]',
}

const TIER_CLASS = { ok: 'tag-ok', warn: 'tag-warn', muted: 'tag-muted' } as const

/** 回测统一入口：五个工作台，一处进入。 */
const WORKBENCHES = [
  { key: 'thermo', label: '大盘温度', desc: '首页仓位建议用的规则，对比只看估值、均线、买入持有' },
  { key: 'custom', label: '自定义规则', desc: '自己组合买卖条件，回测指数、个股或 ETF' },
  { key: 'rotation', label: 'ETF 轮动', desc: '按动量在几只 ETF 之间轮换' },
  { key: 'multifactor', label: '多因子选股', desc: '全市场打分选股、定期调仓' },
] as const

function Cell({ cell }: { cell: OverviewCell }) {
  return (
    <span className={`block ${cell.tone ? TONE_TEXT[cell.tone] : ''}`}>
      <span className="mono">{cell.text}</span>
      {cell.sub && <span className="block text-[11px] leading-tight text-[var(--ink-3)]">{cell.sub}</span>}
    </span>
  )
}

function MetricCell({ row, fn, minSamples }: { row: TrackOverviewRow; fn: (row: TrackOverviewRow, side: 'backtest' | 'live', minSamples?: number) => OverviewCell; minSamples: number }) {
  return (
    <td className="align-top">
      <div className="grid grid-cols-[2.25rem_1fr] gap-x-1.5 gap-y-1 text-xs">
        <span className="text-[var(--ink-3)]">回测</span>
        <Cell cell={fn(row, 'backtest', minSamples)} />
        <span className="text-[var(--ink-3)]">上线</span>
        <Cell cell={fn(row, 'live', minSamples)} />
      </div>
    </td>
  )
}

function OverviewTable({ data }: { data: TrackOverview }) {
  const rows = sortRows(data.rows)
  let lastGroup = ''
  return (
    <div className="table-scroll">
      <table className="table static track-overview min-w-[860px]">
        <thead>
          <tr>
            <th>信号</th>
            <th>分档</th>
            <th title="回测：区间内的样本；上线：发出后已经累计的次数">样本数</th>
            <th title="方向对不对：看多之后涨了、看空之后跌了，算命中">命中率</th>
            <th title="比基线多赚多少：回测按年化，上线按每次信号之后的平均">平均超额</th>
            <th title="最坏的时候跌了多少">最大回撤</th>
          </tr>
        </thead>
        <tbody>
          {rows.flatMap((row) => {
            const out = []
            if (row.group !== lastGroup) {
              lastGroup = row.group
              out.push(
                <tr key={`group-${row.group}`} className="track-group">
                  <th colSpan={6} scope="colgroup" className="text-xs font-semibold text-[var(--ink-2)]">{GROUP_LABEL[row.group]}</th>
                </tr>,
              )
            }
            const tier = TIER_META[row.tier]
            out.push(
              <tr key={`${row.kind}-${row.subject}`} data-tier={row.tier}>
                <td className="align-top">
                  <div className="font-medium text-[var(--ink)]">{row.label}</div>
                  <div className="text-[11px] leading-tight text-[var(--ink-3)]">{row.desc}</div>
                </td>
                <td className="align-top">
                  <span className={`tag ${TIER_CLASS[tier.tone]}`} title={tier.hint}>{tier.label}</span>
                  <div className="mt-1 text-[11px] leading-tight text-[var(--ink-3)]">{row.tierReason}</div>
                </td>
                {emptyRowText(row) ? <td colSpan={4} className="align-top text-xs text-[var(--ink-3)]">{emptyRowText(row)}</td> : <>
                  <MetricCell row={row} fn={samplesCell} minSamples={data.minSamples} />
                  <MetricCell row={row} fn={hitCell} minSamples={data.minSamples} />
                  <MetricCell row={row} fn={excessCell} minSamples={data.minSamples} />
                  <MetricCell row={row} fn={maxDDCell} minSamples={data.minSamples} />
                </>}
              </tr>,
            )
            return out
          })}
        </tbody>
      </table>
    </div>
  )
}

function BacktestEntry() {
  return (
    <section className="panel" aria-label="回测入口" data-ux-block="backtest-entry">
      <div className="panel-head flex-wrap gap-2">
        <strong className="flex items-center gap-1.5"><FlaskConical className="h-4 w-4 text-[var(--accent)]" />回测一个策略</strong>
        <span className="muted text-xs">用历史数据验证规则；结果第一行会用一句话告诉你它比基准多赚还是少赚</span>
        <a className="btn btn-primary ml-auto no-underline" data-ux-block="run-backtest" href={pageHref('backtest')}>
          <Play className="h-4 w-4" />运行回测
        </a>
      </div>
      <div className="grid grid-cols-1 gap-2 p-3 sm:grid-cols-2 xl:grid-cols-4">
        {WORKBENCHES.map((wb) => (
          <a key={wb.key} href={pageHref('backtest', wb.key === 'thermo' ? undefined : { workbench: wb.key })}
            className="rounded-md border border-[var(--line)] px-3 py-2 no-underline hover:border-[var(--accent)]">
            <div className="text-sm font-medium text-[var(--ink)]">{wb.label}</div>
            <div className="text-xs text-[var(--ink-3)]">{wb.desc}</div>
          </a>
        ))}
      </div>
      <p className="m-0 px-3 pb-3 text-xs text-[var(--ink-3)]">
        想把几个策略按权重拼成一个组合？在研究区的<a className="ml-1" href={pageHref('combo')}>多策略母组合</a>。
      </p>
    </section>
  )
}

/** 策略与战绩（#/strategy）第一屏：信号战绩总览；其下是回测统一入口与择时信号。 */
export default function StrategyHome() {
  const [horizon, setHorizon] = useState<(typeof HORIZONS)[number]>(20)
  const [data, setData] = useState<TrackOverview | null>(null)
  const [error, setError] = useState('')

  const load = useCallback((h: number) => {
    setError('')
    setData(null)
    api.trackOverview(h).then(setData, (e: Error) => setError(e.message))
  }, [])
  useEffect(() => { load(horizon) }, [load, horizon])

  const position = useMemo(() => data?.rows.find((row) => row.kind === 'position'), [data])
  const positionText = data ? positionVerdictText(data) : ''

  return (
    <div className="page">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <h1 className="m-0">策略与战绩</h1>
          <p className="sub mt-1" data-ux-block="conclusion-overview">
            {data ? overviewHeadline(data) : '每类信号过去灵不灵：回测和上线以来的真实跟踪分开算'}
          </p>
        </div>
        <div className="seg" role="group" aria-label="看几个交易日后的表现">
          {HORIZONS.map((h) => (
            <button key={h} type="button" className={h === horizon ? 'on' : ''} aria-pressed={h === horizon} onClick={() => setHorizon(h)}>{h} 日</button>
          ))}
        </div>
      </div>

      {positionText && (
        <div role="note" data-ux-block="position-verdict"
          className={`rounded-md border px-3 py-2 text-sm ${position?.tier === 'avoid' ? 'border-[var(--warn)] text-[var(--warn)]' : 'border-[var(--line)] text-[var(--ink-2)]'}`}>
          {positionText}
          {position?.backtest.available && <a className="ml-2 text-xs no-underline" href={pageHref('backtest')}>看回测明细 →</a>}
        </div>
      )}

      <section className="panel overflow-hidden" aria-label="信号战绩总览" data-ux-block="track-overview">
        <div className="panel-head flex-wrap gap-2 border-b border-[var(--line)]">
          <strong>信号战绩总览</strong>
          <span className="muted text-xs">回测是过去的成绩；上线是从开始记录那天起的真实跟踪，满 {data?.minSamples ?? 30} 次到期才给比率</span>
          <span className="ml-auto flex flex-wrap gap-1.5 text-xs">
            {TIER_ORDER.map((tier) => (
              <span key={tier} className={`tag ${TIER_CLASS[TIER_META[tier].tone]}`} title={TIER_META[tier].hint}>{TIER_META[tier].label}</span>
            ))}
          </span>
        </div>
        {error ? <ErrorState title="信号战绩加载失败" error={error} onRetry={() => load(horizon)} />
          : !data ? <LoadingState rows={4} label="正在汇总信号战绩…" />
          : <OverviewTable data={data} />}
      </section>

      <BacktestEntry />

      <Signals />
    </div>
  )
}
