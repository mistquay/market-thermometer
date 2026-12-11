import { useCallback, useContext, useEffect, useRef, useState } from 'react'
import { api } from '../../api'
import type { DataHealth, DataHealthDomain, HomeBreadthEvent, HomeIndicesEvent, HomeMarket, MarketStatus, MyDay, MyDayQuote, Overview } from '../../api/types'
import { useJobFinished } from '../../hooks/useJobFinished'
import { useLiveStream } from '../../hooks/useLiveStream'
import { useUIModules } from '../../hooks/useUIModules'
import { useVisibilityPoll } from '../../hooks/useVisibilityPoll'
import { InitProgress } from '../../InitProgress'
import { OverviewDataContext } from '../../overviewContext'
import { pageHref } from '../../navigationModel'
import { ImportantNewsRail } from '../news/ImportantNewsRail'
import ResearchBrief from '../../ResearchBrief'
import { useCoreSyncFix } from '../../useCoreSyncFix'
import { useToast } from '../../ui/Feedback'
import { DATA_HEALTH_EVENT, startHealthFix } from '../../ui/HealthDot'
import { IndustryHeatPanel } from './IndustryHeatPanel'
import { RankPanel, UnusualPanel, WatchworthyPanel, WeekEventsPanel } from './LowerPanels'
import { MarketStrip } from './MarketStrip'
import { MyDayPanel } from './MyDayPanel'
import { DataStatusPanel, PositionPanel } from './PositionPanel'
import { applyQuotes, marketConclusion, PHASE_TITLE, todayPhase } from './todayModel'
import './today.css'

const errText = (e: unknown) => (e instanceof Error ? e.message : String(e))

type HomeEvents = { home_indices: HomeIndicesEvent; home_breadth: HomeBreadthEvent }
type MyDayEvents = { myday_quotes: { items: MyDayQuote[]; asOf: string }; myday_changed: { at: string } }

const PHASE_NOTE: Record<string, string> = {
  init: '首次初始化中：已完成的部分会立刻解锁，其余区块显示进度。',
  pre: '盘前：市场带是上一交易日收盘；“我的今天”列出昨晚到今晨与你的股票有关的公告和资讯。',
  lunch: '午间休市：数字停在 11:30，13:00 继续更新。',
  post: '已收盘：数据定格在今天收盘，下面有今日复盘。',
  holiday: '今天休市：数据是最近一个交易日的收盘。',
}

/**
 * V8 首页“今日”（方案第 7 节）：一进来就知道今天市场怎么样、我的股票有没有事、该加仓还是减仓（这个建议靠不靠谱）、
 * 还有哪些值得看、哪些数据不对。每个面板第一行是一句结论；数据不足时写缺什么、怎么补，不用 0 和“—”冒充。
 * 盘前、盘中、盘后、初始化中四种状态由顶栏市场状态与数据健康决定。
 */
export default function TodayPage() {
  const { setData: publishOverview } = useContext(OverviewDataContext)
  const [status, setStatus] = useState<MarketStatus | null>(null)
  const [market, setMarket] = useState<HomeMarket | null>(null)
  const [myday, setMyDay] = useState<MyDay | null>(null)
  const [mydayError, setMyDayError] = useState('')
  const [overview, setOverview] = useState<Overview>()
  const [overviewError, setOverviewError] = useState('')
  const [health, setHealth] = useState<DataHealth | null>(null)
  const [healthError, setHealthError] = useState('')
  const [fixing, setFixing] = useState('')
  const coreFix = useCoreSyncFix()
  const toast = useToast()
  const mydayTimer = useRef<number | undefined>(undefined)
  // 涨跌榜与盘中异动可在设置里隐藏（模块键 tdxTopBoard / tdxUnusual，默认显示）。
  const { modules } = useUIModules()

  const loadStatus = useCallback(() => api.marketStatus().then(setStatus, () => {}), [])
  const loadMarket = useCallback(() => api.homeMarket().then(setMarket, () => {}), [])
  const loadMyDay = useCallback(() => api.homeMyDay().then((d) => { setMyDay(d); setMyDayError('') }, (e) => setMyDayError(errText(e))), [])
  const loadOverview = useCallback(() => api.overview().then((d) => { setOverview(d); publishOverview(d); setOverviewError('') }, (e) => setOverviewError(errText(e))), [publishOverview])
  const loadHealth = useCallback(() => api.dataHealth().then((d) => { setHealth(d); setHealthError('') }, (e) => setHealthError(errText(e))), [])
  const reloadAll = useCallback(() => {
    void loadMarket()
    void loadMyDay()
    void loadOverview()
    void loadHealth()
  }, [loadMarket, loadMyDay, loadOverview, loadHealth])

  // 旧首页的 tab 书签（#/today?tab=brief 等）现在在研究区“估值与温度计”。
  useEffect(() => {
    const query = new URLSearchParams(location.hash.split('?')[1] ?? '')
    if (['market', 'trend', 'brief', 'model'].includes(query.get('tab') ?? '')) location.replace(pageHref('valuation', Object.fromEntries(query)))
  }, [])
  useEffect(() => {
    void loadStatus()
    reloadAll()
  }, [loadStatus, reloadAll])
  useEffect(() => () => window.clearTimeout(mydayTimer.current), [])
  // 任何后台同步结束（初始化阶段、修复、收盘同步）都刷新首页。
  useJobFinished(() => reloadAll())
  useEffect(() => {
    const onHealth = () => { void loadHealth() }
    window.addEventListener(DATA_HEALTH_EVENT, onHealth)
    return () => window.removeEventListener(DATA_HEALTH_EVENT, onHealth)
  }, [loadHealth])
  useVisibilityPoll(() => { void loadStatus(); void loadHealth() }, 60_000)

  const live = !!status?.live || status?.phase === 'auction' || status?.phase === 'preopen'
  // 推送：指数 3 秒一跳、每轮全市场扫描后的家数；断线时每 12 秒兜底拉一次。
  useLiveStream<HomeEvents>('home', {
    home_indices: (ev) => setMarket((m) => (m ? { ...m, indices: ev.indices, indicesAsOf: ev.asOf, indicesError: ev.error } : m)),
    home_breadth: (ev) => setMarket((m) => (m ? { ...m, ...ev, sufficient: true, reason: undefined, stale: false, note: undefined } : m)),
  }, async () => { await loadMarket(); return {} })
  useLiveStream<MyDayEvents>('myday', {
    myday_quotes: (ev) => setMyDay((d) => (d ? applyQuotes(d, ev.items ?? []) : d)),
    myday_changed: () => {
      window.clearTimeout(mydayTimer.current)
      mydayTimer.current = window.setTimeout(() => { void loadMyDay() }, 800)
    },
  }, async () => { await loadMyDay(); return {} })
  // 还没扫完全市场时每 10 秒看一次（推送到了会直接更新）。
  useVisibilityPoll(() => loadMarket(), market && !market.sufficient ? 10_000 : null)

  const fixDomain = useCallback(async (domain: DataHealthDomain) => {
    setFixing(domain.domain)
    try {
      toast.success(await startHealthFix(domain))
      void loadHealth()
    } catch (e) {
      toast.error(errText(e))
    } finally {
      setFixing('')
    }
  }, [toast, loadHealth])
  const fixByKey = useCallback((key: string) => {
    const domain = health?.domains.find((d) => d.domain === key)
    if (domain) void fixDomain(domain)
    else location.hash = '#/system/data'
  }, [health, fixDomain])

  const phase = todayPhase(status, !!health?.initializing)
  const today = status?.date ?? ''
  const suggested = overview?.position ? overview.position.weight : null
  const mineCodes = (myday?.rows ?? []).filter((r) => r.kind === 'stock').map((r) => r.code)
  const mineNames = Object.fromEntries((myday?.rows ?? []).map((r) => [r.code, r.name]))
  const conclusion = marketConclusion(market)
  return (
    <div className="page today-page" data-phase={phase}>
      <h1 className="sr-only">今日</h1>
      {phase === 'init' && <InitProgress variant={overview?.last ? 'compact' : 'full'} onPhaseSettled={reloadAll} />}
      <MarketStrip data={market} today={today} />
      {(conclusion || PHASE_NOTE[phase]) && <p className="m-0 -mt-1 text-xs text-[var(--ink-2)]" role="status">
        {status && <span className="tag tag-muted mr-2">{PHASE_TITLE[phase]}</span>}
        {conclusion && <b className="text-[var(--ink)]">{conclusion}。</b>}{market?.note ? ` ${market.note}。` : ''}{PHASE_NOTE[phase] ? ` ${PHASE_NOTE[phase]}` : ''}
      </p>}
      <div className="today-r2">
        <MyDayPanel data={myday} error={mydayError} onRetry={() => void loadMyDay()} suggested={suggested} today={today} />
        <IndustryHeatPanel live={live} today={today} onFix={fixByKey} />
        <div className="today-side">
          <PositionPanel data={overview} error={overviewError} onFix={() => { void coreFix.start().then(() => loadHealth()) }} fixBusy={coreFix.busy} fixMessage={coreFix.message} />
          <DataStatusPanel health={health} error={healthError} fixing={fixing} onFix={(d) => void fixDomain(d)} />
        </div>
      </div>
      <div className="today-r3">
        {modules?.tdxTopBoard !== false && <RankPanel breadth={market?.sufficient ? market.breadth : undefined} live={live} />}
        {modules?.tdxUnusual !== false && <UnusualPanel live={live} />}
        <WatchworthyPanel />
        <ImportantNewsRail />
      </div>
      <div className="today-r4">
        <WeekEventsPanel codes={mineCodes} names={mineNames} />
        {(phase === 'post' || phase === 'holiday') ? <section className="panel" aria-label="今日复盘" data-ux-block="brief">
          <div className="panel-head border-b border-[var(--line)]"><h2 className="m-0 text-base font-semibold">今日复盘</h2><span className="muted text-xs">盘后投研简报</span></div>
          <div className="p-3"><ResearchBrief /></div>
        </section> : <section className="panel" aria-label="今日复盘" data-ux-block="brief">
          <div className="panel-head border-b border-[var(--line)]"><h2 className="m-0 text-base font-semibold">今日复盘</h2></div>
          <p className="muted m-0 p-3 text-xs">收盘后（15:00 之后）这里显示今天的盘后投研简报；往日简报在<a href="#/research/valuation?tab=brief">估值与复盘</a>。</p>
        </section>}
      </div>
      <p className="disclaimer">指标只客观反映市场在历史中的冷热与估值位置，候选与战绩都是历史统计，不构成买卖建议。</p>
    </div>
  )
}
