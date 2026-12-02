// 后端 JSON API 的类型与调用封装。

export type Coverage = {
  metric: string
  source: string
  first: string
  last: string
  count: number
  fetchedAt: string
}

export type SourceOption = {
  name: string
  label: string
}

export type Metric = {
  id: string
  market: string
  name: string
  unit: string
  lagDays: number
  note?: string
  derived?: boolean
  route: string[]
  routeLabels?: string[]
  availableSources?: SourceOption[]
  behindTradingDays?: number
  coverage: Coverage[] | null
  first: string
  last: string
  days: number
  sources: { source: string; label: string; first: string; last: string; days: number; priority?: number }[]
}

export type Point = { date: string; value: number }
export type Series = { metric: string; source: string; sourceLabel?: string; points: Point[] }

export type JobStatus = {
  id: number
  kind: 'sync' | 'sync-core' | 'sync-fast' | 'daily-maintenance' | 'backfill' | 'breadth' | 'breadth-backfill' | 'funds' | 'crosscheck' | 'gapfill' | 'names' | 'ext-backfill' | 'derived' | 'fundamentals' | 'cn-index-warmup' | 'global-index-warmup'
  phase?: 'core' | 'watchlist' | 'stocks' | 'derived'
  cancelable?: boolean
  cancelRequested?: boolean
  etaSec?: number
  state: 'running' | 'done' | 'failed' | 'partial' | 'canceled'
  total: number
  done: number
  current: string
  log: string[] | null
  startedAt: string
  finishedAt?: string
}

export type JobRun = {
  id: number
  job: string
  status: string
  detail: string
  startedAt: string
  finishedAt: string
}

export type FundInfo = { code: string; name: string; type: string }
export type FundNAV = { date: string; nav: number; accNav: number }
export type WatchedFund = FundInfo & { first: string; last: string; count: number; nav: number; accNav: number; addedAt: string }

export type Num = number | null

export type DayScore = {
  date: string
  close: Num
  erp: Num
  v: Num
  tier: '' | 'cheap' | 'fair' | 'expensive'
  heat: Num
  leverage: Num
  breadth: Num
  rsiD: Num
  rsiW: Num
  rMix: Num
  t: [Num, Num, Num, Num]
  tBase: Num
  tPct: Num
  tS: Num
  nLow: number
  nHigh: number
  degraded: boolean
}

export type ValuationMode = 'erp' | 'pe' | 'blend' | 'neutral'

export type Params = {
  cheapBelow: number
  expensiveAbove: number
  extreme: number
  weights: [number, number, number, number]
  valuationMode?: ValuationMode
  [k: string]: unknown
}

export type SignalEvent = {
  date: string
  type: 'ARMED_BOTTOM' | 'ARMED_TOP' | 'BUY_DIP' | 'SELL_PEAK' | 'DISARMED' | 'VALUATION_TIER_CHANGE' | 'DATA_DEGRADED' | string
  reason: string
  observe: boolean
  close: Num
  tS: Num
  v: Num
  tier: string
}

export type SignalsResp = { paramsVersion: string; events: SignalEvent[]; phase: string; phaseDate: string }

export type SignalParams = Record<string, number>
export type FullParams = Record<string, unknown> & { signal: SignalParams; weights: number[]; valuationMode?: ValuationMode }

export type ERPHistory = {
  code: string; name: string; dates: string[]; erp: Num[]; pe: Num[]; bondY10: Num[]; close: Num[]
  latestDate: string; latest: Num; mean: Num; plus1Std: Num; plus2Std: Num; minus1Std: Num; minus2Std: Num
  percentiles: Record<'3y' | '5y' | '10y' | 'all', Num>
}

export type ParamSet = { version: string; name: string; active: boolean; createdAt: string; params: FullParams }
export type ParamsResp = { sets: ParamSet[]; defaults: FullParams; defaultsVersion: string }

export type HStat = { n: number; median: Num; mean: Num; winRate: Num }
export type BtGroup = { source: string; side: number; period: 'all' | 'in' | 'out'; n: number; horizons: HStat[]; maeMedian: Num }
export type BtSignal = SignalEvent & { source: string; side: number; rets: Num[]; mae: Num }
export type BtStrategy = {
  name: string; label: string; totalRet: number; cagr: number; maxDD: number; exposure: number; switches: number; equity: number[]; position?: number[]
  sharpe?: Num; sortino?: Num; calmar?: Num; informationRatio?: Num; turnover?: Num
}
export type RiskFreeMode = 'fixed' | 'bond10y'
export type BtConfig = { from: string; to: string; split: string; horizons: number[]; maeWindow: number; costBps?: number; execLag?: number; riskFree?: RiskFreeMode; cashYield?: 'none' | 'fixed' | 'bond10y'; cashRate?: number; benchmark?: 'price' | 'total_return' }
export type AblationPeriod = {
  thermoRet: number; thermoDD: number; layeredRet: number; layeredDD: number; valRet: number; holdRet: number; buys: number; sells: number
}
export type AblationRow = { key: string; label: string; desc: string; params: FullParams; all: AblationPeriod; in: AblationPeriod; out: AblationPeriod }
export type AblationResp = { from: string; split: string; costBps: number; execLag?: number; rows: AblationRow[]; elapsedMs: number }
export type RadarRow = {
  code: string; name: string; style: string; isTR?: boolean; date: string; close: number
  pe: Num; peDate?: string; peDegraded?: boolean; erp: Num; pePct5Y: Num; pePct10Y: Num; ret20d: Num; ret60d: Num; ret250d: Num; ma200Dist: Num; tier: string; error?: string
}
export type RadarResp = { asOf: string; stale: boolean; bondY10: Num; bondDate?: string; trSpread1y?: Num; trSpread5y?: Num; items: RadarRow[] }
export type BtResult = {
  config: BtConfig
  from: string
  to: string
  days: number
  signals: BtSignal[] | null
  groups: BtGroup[] | null
  baseRate: HStat[]
  strategies: BtStrategy[]
  dates: string[]
  close: number[]
  benchmark?: number[]
  benchmarkName?: string
  corrNames: string[] | null
  corr: Num[][] | null
  events: SignalEvent[] | null
}
export type RobustOutcome = {
  buySignals: number; sellSignals: number; few: boolean; error?: string
  strategies: { name: string; totalRet: number; cagr: number; maxDD: number }[]
}
export type RobustResp = {
  paramsVersion: string; ratio: number; from: string; elapsedMs: number
  base: RobustOutcome
  rows: { group: string; label: string; level: number; values: string; skip?: string; outcome?: RobustOutcome }[]
  years: { from: string; to: string; label: string; outcome: RobustOutcome }[]
}
export type BacktestResp = { paramsVersion: string; activeVersion: string; params: FullParams; elapsedMs: number; result: BtResult }
export type TemperatureLabCandidate = { params: FullParams; version: string; trainSharpe: number; trainReturn: number; outSharpe: number; outReturn: number; outDrawdown: number; stabilityPenalty: number; score: number; windows?: number }
export type TemperatureLabResp = { activeVersion: string; activeOutSharpe?: number; activeOutReturn?: number; activeOutDrawdown?: number; count: number; windows?: number; trainMonths?: number; testMonths?: number; stepMonths?: number; cancelable: boolean; candidates: TemperatureLabCandidate[]; heatmap?: { x: number; y: number; value: number; version: string }[]; oosCurve?: { dates: string[]; equity: number[]; benchmark: number[] } }
export type FactorResearchResp = { asOf: string; from: string; to: string; samples: number; factors: { key: string; label: string; months: number; rankIc: number; ir: number; turnover: number; quintiles: number[]; decay: number[]; sampleCount: number }[] }

export type Overview = {
  market: string
  index: string
  paramsVersion: string
  paramsName?: string
  params: Params
  raw?: { pe?: number | null; peDate?: string; peDegraded?: boolean; bondY10?: number | null; bondDate?: string }
  position?: { tier: string; base: number; overlay: number; weight: number; lastSignal?: string }
  last?: DayScore
  prev?: DayScore
  recent?: { date: string; close: Num; tS: Num; v: Num; erp?: Num }[]
  phase?: string
  recentEvents?: SignalEvent[] | null
}
export type ModelHealth = { status: 'green' | 'yellow' | 'red'; message: string; generatedAt: string; periods: { key: string; label: string; from: string; to: string; thermometer: number; layered: number; valuation: number; hold: number; ma200: number; excessValuation: number; excessHold: number; excessMA200: number; maxDDDiff: number; sharpeDiff: number }[] }

export type AppConfig = {
  listen: string
  allowedHosts?: string[]
  dbPath: string
  tickDbPath: string
  httpProxy: string
  backfillStart: string
  sources: { enabled: string[] | null; routes: Record<string, string[]>; options: Record<string, Record<string, unknown>> }
  stocks: { sources: string[] | null; fundSources: string[] | null; skipFunds: boolean; concurrency: number; options: Record<string, Record<string, unknown>> }
  funds: { sources: string[] | null }
  plugins?: { dir: string; command: string[]; timeoutS: number; config?: Record<string, string>; disabled?: boolean }[] | null
  crypto: { sources: string[] | null; symbols: string[] | null; history: Record<string, number>; everyMin: number; proxy: boolean; options: Record<string, Record<string, unknown>> }
  polymarket: {
    source: string; series: string[] | null; historyDays: number; everyMin: number; proxy: boolean
    book: { everyMs: number; levels: number; keepDays: number; series?: string[] | null; ws: boolean }
    strategy: { shadow: boolean; minEdge: number; df: number }
  }
}
export type SnapshotInfo = {
  name: string
  createdAt: string
  bytes: number
  tables: Record<string, number>
}

export type EngineStats = {
  metaEngine: string
  metaPath: string
  metaBytes: number
  duckEngine: string
  duckPath: string
  duckBytes: number
  tickEngine: string
  tickPath: string
  tickBytes: number
  snapshots?: SnapshotInfo[]
}

export type AppConfigResp = {
  config: AppConfig
  defaults: AppConfig
  source: string
  updatedAt: string
  dbPath: string
  tickDbPath: string
  engineStats?: EngineStats
  hotReloadKeys: string[]
  restartKeys: string[]
  pluginsReadOnly: boolean
}

export type ScoreSeries = {
  paramsVersion: string
  dates: string[]
  tiers: string[]
  series: Record<'close' | 'v' | 'tS' | 't1' | 't2' | 't3' | 't4', Num[]>
  thresholds: { cheap: number; expensive: number; extreme: number }
}

export type NotifyField = { key: string; label: string; help?: string; type?: string; secret?: boolean; required?: boolean }
export type NotifyKind = { name: string; label: string; fields: NotifyField[] }
export type NotifyChannel = { id: number; kind: string; kindLabel: string; name: string; config: Record<string, string>; enabled: boolean }
export type NotifyLog = { key: string; title: string; result: string; sentAt: string }
export type NotifyState = {
  kinds: NotifyKind[]; channels: NotifyChannel[]; logs: NotifyLog[]; signals: boolean; since: string; daily: boolean; weekly: boolean
  dailyBrief: boolean; dailyBriefModel: boolean
  opsAlerts: boolean; scheduleStart: string; scheduleDeadline: string
}
export type AuditEntry = { id: number; at: string; actor: string; action: string; target: string; detail: Record<string, unknown> }
export type PMTickHealth = {
  symbol: string; samples: number; first: number; last: number
  p50Ms: number; p95Ms: number; p99Ms: number; maxGapMs: number; gapsOver10s: number; uptimeRatio: number
}
export type ChannelInput = { kind: string; name: string; config: Record<string, string>; enabled: boolean }

export type QRun = { from: string; to: string; days: number }
export type QDiff = { code: string; src: string; date: string; kind: string; local: number; source: number; recent: boolean }
export type CrossSource = {
  source: string; codes: number; compared: number; close: number; mult: number
  onlySource: number; onlyLocal: number; recent: number; errors?: string[]; skipped?: string
}
export type QualityReport = {
  calendarLast: string
  freshness: { id: string; name: string; source: string; last: string; expected: string; behind: number }[]
  coverage: { date: string; count: number; low: boolean }[] | null
  windowFrom: string
  gapStocks: number
  gapDays: number
  gaps: { code: string; missing: number; runs: QRun[] }[]
  crossCheck: { at: string; from: string; recentFrom: string; codes: string[]; sources: CrossSource[]; diffs: QDiff[] | null; truncated: boolean } | null
  pmTick?: PMTickHealth[] | null
  elapsedMs: number
}

export type PluginSource = {
  id: string
  name: string
  url: string
  builtin: boolean
  updatedAt?: string
}

export type PluginInfo = {
  id: string
  name: string
  kind: string
  kindLabel: string
  version: string
  latestVersion?: string
  updateAvailable?: boolean
  label: string
  description?: string
  author?: string
  category?: string
  uiModule?: string
  icon?: string
  tags?: string[]
  recommended?: boolean
  runtime?: string
  sourceId?: string
  sourceName?: string
  installed: boolean
  builtin?: boolean
  enabled: boolean
  state: string
  editable: boolean
  testable: boolean
  uninstallable?: boolean
  metrics?: { id: string; name?: string; unit?: string }[]
  capabilities?: string[]
  config?: NotifyField[]
  values?: Record<string, string>
  process?: { running: boolean; disabled: boolean; pid?: number; starts: number; lastError?: string; stderr: string[]; command: string[]; dir: string }
}

export type PluginsCatalogResp = {
  items: PluginInfo[]
  sources: PluginSource[]
  modules: Record<string, boolean>
}

export type SecurityHit = { code: string; kind: 'stock' | 'fund' | 'ofund'; name: string; type?: string; hasData: boolean; delisted?: boolean }

export type AlertTarget = { kind: 'stock' | 'fund' | 'crypto'; code: string; name: string }
export type AlertMetric = 'price' | 'change_pct' | 'pe_pct' | 'rsi14'
export type PriceAlertInput = AlertTarget & {
  metric: AlertMetric; op: 'gte' | 'lte'; threshold: number; cooldownMin: number; enabled: boolean; note: string
}
export type PriceAlert = PriceAlertInput & { id: number; createdAt: number; lastTriggeredAt: number }
export type PriceAlertLog = AlertTarget & { id: number; alertId: number; metric: AlertMetric; value: number; message: string; triggeredAt: number }
export type CompositeMetric = 'price' | 'change_pct' | 'ma20' | 'rsi14' | 'valuation_pct' | 'thermo_tier' | 'factor_rank'
export type CompositeCondition = { kind: 'stock' | 'fund' | 'crypto' | 'index'; code: string; metric: CompositeMetric; op: 'gte' | 'lte' | 'gt' | 'lt' | 'cross_up' | 'cross_down'; threshold: number; rankN?: number }
export type CompositeAlert = { id: number; name: string; logic: 'and' | 'or'; conditions: CompositeCondition[]; enabled: boolean; cooldownMin: number; muteStart?: string; muteEnd?: string; lastTriggeredAt: number; createdAt: number }
export type CalendarEvent = { id: string | number; kind?: string; code?: string; type?: string; title: string; series?: string; date?: string; start?: string; end?: string; source?: string; closed?: boolean }
export type IndustryAttribution = { asOf: string; benchmark: number; portfolio?: number; items: { category: string; portfolioWeight: number; benchmarkWeight: number; portfolioReturn: number; benchmarkReturn: number; allocationEffect: number; selectionEffect: number; activeContribution: number }[] }
export type PortfolioItem = { kind: string; code: string; weight: number; name?: string }
export type PortfolioData = { id: number; name: string; note: string; start: string; items: PortfolioItem[]; updatedAt: string }
export type PfStats = { totalRet: number; cagr: number; vol: number; maxDD: number; sharpe: number | null }
export type PortfolioAnalysis = {
  portfolio: PortfolioData
  elapsedMs: number
  result: {
    from: string; to: string; dates: string[]; nav: number[]; benchNav: number[]; drawdown: number[]
    stats: PfStats; bench: PfStats; beta: number | null; benchCorr: number | null
    assets: (PfStats & { key: string; label: string; weight: number; endWeight: number; first: string; last: string; stale: boolean; contribution: number })[]
    corrKeys: string[]; corr: (number | null)[][]
    years: { year: string; ret: number; bench: number; excess: number }[]
    missing: string[]; note?: string
    rebalance?: string; rebalances?: number
    dca?: { monthly: number; months: number; invested: number; finalValue: number; totalRet: number; benchValue: number; benchRet: number } | null
  }
}
export type FrontierPoint = { vol: number; ret: number; sharpe: Num }
export type PortfolioAllocation = FrontierPoint & { method: string; weights: Record<string, number>; riskContribution: Record<string, number> }
export type PortfolioStress = { return: number; maxDrawdown: number; recoveryDays: Num }
export type PortfolioAdvanced = {
  allocation: { from?: string; to?: string; samples: number; assets: { key: string; label: string; weight: number }[]; missing: string[];
    corr: Num[][] | null; allocations: PortfolioAllocation[] | null; cloud: FrontierPoint[] | null; frontier: FrontierPoint[] | null; note?: string }
  stress: { name: string; from: string; to: string; dataFrom?: string; dataTo?: string;
    portfolio: PortfolioStress | null; equal: PortfolioStress | null; benchmark: PortfolioStress | null }[]
}

export type FactorWeights = Record<'value' | 'quality' | 'dividend' | 'growth' | 'momentum' | 'lowVol', number>

export type ScreenerRow = {
  code: string; kind: 'stock' | 'fund'; name: string; date: string; close: number
  ret20: number | null; ret60: number | null; aboveMa200: boolean | null; distMa200: number | null
  peTtm: number | null; pb: number | null; pePct5Y: number | null; pbPct5Y: number | null
  totalMv: number | null; amount: number | null; watched?: boolean
  ret20Fwd?: number | null; ret60Fwd?: number | null; ret120Fwd?: number | null
  roe: Num; divYieldTtm: Num; profitYoY: Num; debtRatio: Num; vol20: Num
  compositeScore?: number; factorScores?: FactorWeights
}
export type ScreenerHorizonStat = {
  days: number; sample: number; avgRet: Num; medianRet: Num; winRate: Num; benchRet: Num; alpha: Num
}
export type ScreenerBacktestSummary = {
  asOf: string; horizons: ScreenerHorizonStat[]
}
export type ScreenerPreset = {
  id: number; name: string; filtersJson: string; createdAt: string
}
export type SectorETFRow = {
  code: string; name: string; category: string; date: string; close: number
  ret5d: Num; ret20d: Num; ret60d: Num; ret250d: Num; distMa200: Num
  temp: number; status: 'cold' | 'cool' | 'warm' | 'hot'
}

export type MarketBreadth = {
  asOf: string; stockCount: number; comparedCount: number
  distribution: { key: string; count: number }[]
  movingAverage: { period: number; above: number; coverage: number }[]
  themes: { code: string; name: string; date: string; ret1d: Num; ret5d: Num; ret20d: Num; distMa20: Num }[]
}
export type StyleGroup = {
  stale: boolean; behindTradingDays: number
  id: string; title: string; left: { code: string; name: string }; right: { code: string; name: string }; etfPool: string[]
  asOf: string; momentum20: Num; momentum60: Num; percentile: number; samples: number; leader: string
  series: { date: string; value: number }[]
}

export type FreshnessKey = 'core' | 'stocks' | 'fundamentals' | 'cn-indices' | 'global-indices' | 'crypto'
export type SourceHealth = { host: string; requests: number; successes: number; failures: number; forbidden: number; notImplemented: number; lastStatus: number; lastMs: number; lastAt: string }
export type FreshnessSettings = { prewarmIndices: boolean; weeklyFundamentals: boolean; firstBackfill: boolean; fullStocksMode: 'delayed' | 'manual' }
export type FreshnessReport = { settings: FreshnessSettings; domains: {
  key: FreshnessKey; name: string; latest: string; expected: string; covered: number; current: number; total: number
  status: 'missing' | 'lagging' | 'partial' | 'fresh' | 'disabled'; detail?: string
}[] }

export type WorkspaceGroup = 'strategies' | 'rotations' | 'params' | 'portfolios' | 'watchlist' | 'presets' | 'alerts' | 'notes'
export type WorkspaceImportReport = { groups: Partial<Record<WorkspaceGroup, { added: number; skipped: number; unlinked?: number }>>; confirm: string }
export type ScreenerResp = {
  asOf: string; universe: number; total: number; watched?: number; elapsedMs: number; items: ScreenerRow[]
  backtest?: ScreenerBacktestSummary | null
  factorWeights?: FactorWeights
  neutralFactors?: (keyof FactorWeights)[]
  fundamentalCoverage: { covered: number; total: number }
}
export type ResearchNote = { id: number; target: string; title: string; content: string; tags: string; createdAt: string; updatedAt: string }

export type CustomTarget = { kind: 'index' | 'stock' | 'fund'; code: string; name: string }
export type CustomRuleType =
  | 'ma_cross'
  | 'price_ma'
  | 'rsi'
  | 'macd'
  | 'boll'
  | 'roc'
  | 'bias'
  | 'kdj'
  | 'drawdown'
  | 'breakout'
  | 'vol_ratio'
  | 'atr_pct'
  | 'thermo'
  | 'valuation'
  | 'pe'
  | 'pb'
  | 'roe' | 'div_yield' | 'profit_yoy' | 'debt_ratio'
export type CustomRuleOp = 'cross_up' | 'cross_down' | 'gt' | 'gte' | 'lt' | 'lte'
export type CustomRule = { type: CustomRuleType; op: CustomRuleOp; param1?: number; param2?: number; value?: number }
export type CustomSpec = {
  plugin?: string; pluginSettings?: Record<string, number>
  target: CustomTarget
  benchmark?: string
  buyLogic: 'and' | 'or'
  buyRules: CustomRule[]
  sellLogic: 'and' | 'or'
  sellRules: CustomRule[]
  positionPct: number
  buyStepPct?: number
  sellStepPct?: number
  cooldownDays?: number
  addDropPct?: number
  stopLossPct: number
  takeProfitPct: number
  trailingPct: number
  from: string
  to?: string
  split: string
  costBps: number
  execLag?: number
  riskFree?: RiskFreeMode
  initialCash?: number
  roundLots?: boolean
}
export type RotationSpec = {
  universe: string[]; lookback: number; factor: 'roc' | 'sharpe' | 'slope_r2'; frequency: 'days' | 'weekly' | 'monthly'
  every: number; top: number; weighting: 'equal' | 'inverse_vol'; filter: 'none' | 'positive' | 'ma'; filterMA: number
  safeAsset: string; costBps: number; from: string; to: string; split: string
}
export type YearlyStat = { year: string; return: number; benchmark: number; excess: number; maxDD: number }
export type RotationResult = {
  spec: RotationSpec; dates: string[]; equity: number[]; benchEquity: number[]; weights: Record<string, number[]>
  target: Record<string, number>; targetDate: string; turnover: number; rebalances: number
  summary: CustomMetrics; inSample?: CustomMetrics; outSample?: CustomMetrics; yearly: YearlyStat[]
  trades?: (CustomTrade & { code: string })[]
}
export type ComboMetrics = { totalRet: number; cagr: Num; sharpe: Num; maxDD: number; from: string; to: string }
export type ComboRun = {
  members: ({ strategyId: number } | { thermo: string })[]; weights: number[]
  rebalance: 'fixed_monthly' | 'fixed_quarterly' | 'inverse_vol_monthly' | 'inverse_vol_quarterly'
  period: { split: string; from: string; to: string }
}
export type ComboResult = {
  dates: string[]; equity: number[]; drawdown: number[]; members: { name: string; equity: number[] }[]
  initialWeights: number[]; finalWeights: number[]; rebalances: number; correlation: Num[][]; split: string
  summary: ComboMetrics; inSample?: ComboMetrics; outSample?: ComboMetrics; yearly: YearlyStat[]
  comparison: { sharpeMember: string; sharpeDelta: Num; drawdownMember: string; drawdownDelta: number; benchmarkMember: string }
}
export type CustomStrategyItem = { id: number; name: string; description: string; spec: CustomSpec & { rotation?: RotationSpec }; createdAt: string; updatedAt: string; watchEnabled: boolean; lastSignalDate?: string; lastSignalSide?: 'buy' | 'sell' | 'rebalance'; lastSignalSummary?: string }
export type CustomStrategyTemplate = { id: string; name: string; description: string; spec: CustomSpec }
export type StrategyIndex = { code: string; name: string }
export type CustomTrade = {
  buyDate: string; buyPrice: number; sellDate: string; sellPrice: number
  holdDays: number; ret: number; buyWhy: string; sellWhy: string; tranches?: number; open?: boolean
}
export type CustomSignalMark = { date: string; side: 'buy' | 'sell'; price: number; reason: string }
export type CustomMetrics = {
  period: string; from: string; to: string; days: number
  totalRet: number; cagr: number; maxDD: number; sharpe: number; exposure: number
  trades: number; winRate: number; profitFactor: number
  benchRet: number; benchCAGR: number; benchMaxDD: number
}
export type CustomBacktestResult = {
  ohlcFallbackDays?: number
  spec: CustomSpec; from: string; to: string; days: number
  dates: string[]; close: number[]; equity: number[]; benchEquity: number[]; position: number[]
  marks: CustomSignalMark[] | null; trades: CustomTrade[] | null
  summary: CustomMetrics; inSample?: CustomMetrics; outSample?: CustomMetrics
  yearly: YearlyStat[]
}
export type ScanAxis = { field: string; side?: 'buy' | 'sell'; rule?: number; values: number[] }
export type ScanResult = { axes: ScanAxis[]; cells: { return: number; sharpe: number; maxDD: number }[][] }
export type DiagnosticsConfig = { axis: ScanAxis; trainMonths: number; testMonths: number; stepMonths: number; runs: number }
export type WalkWindow = { trainFrom: string; trainTo: string; testFrom: string; testTo: string; selected: number; trainRet: number; testRet: number; benchRet: number; excess: number; winRate: Num }
export type StrategyDiagnosticsResult = {
  walk: { windows: WalkWindow[]; dates: string[]; equity: number[]; benchmark: number[] }
  monteCarlo: { runs: number; trades: number; seed: number; p5: number; p25: number; p50: number; p75: number; p95: number; drawdownP95: number; lossRate: number } | null
  tradeCount: number
}
export type StrategyDraft = Pick<CustomSpec, 'buyLogic' | 'buyRules' | 'sellLogic' | 'sellRules' | 'stopLossPct' | 'takeProfitPct' | 'trailingPct'>
export type ResearchBrief = { date: string; sections: { title: string; lines: string[] }[]; narrative?: string; modelError?: string; modelUsed?: boolean; createdAt?: string }

export type SecuritySeries = {
  kind: string; code: string; name: string; dates: string[]; close: number[]; adjusted: number[]
  hasMore?: boolean; needsRefresh?: boolean
  // 扩展字段（只有股票、且回填过时才有），与 dates 对齐
  open?: (number | null)[]; high?: (number | null)[]; low?: (number | null)[]; volume?: (number | null)[]
  peTtm?: (number | null)[]; pb?: (number | null)[]; totalMv?: (number | null)[]; extFrom?: string
}

export type QuoteLevel = { price: number; vol: number }
export type LiveQuote = {
  kind: string; code: string; name: string
  price: number; preClose: number; open: number; high: number; low: number
  change: number; changePct: number; volume: number; amount: number
  date: string; time: string; trading: boolean; source: string
  bids?: QuoteLevel[]; asks?: QuoteLevel[]
}
export type IntradayBar = { t: number; label: string; o: number; h: number; l: number; c: number; v: number }
export type IntradayResp = {
  kind: string; code: string; interval: string; source: string
  offset: number; nextOffset: number; hasMore: boolean; trading: boolean
  bars: IntradayBar[]
}

export type SimParams = {
  commissionRate: number; minCommission: number; stampDuty: number; slippageBps: number; lotSize: number
  expireDays: number; maxOrderAmount: number; checkPriceLimit?: boolean
}
export type SimFollowMode = 'off' | 'proposal' | 'auto_sim'
export type SimAccount = { id: number; name: string; cash: number; start: string; params: SimParams; note: string; createdAt: string; followStrategyId: number; followMode: SimFollowMode }
export type SimOrder = {
  id: number; code: string; kind: string; side: 'buy' | 'sell'; qty: number; placedDate: string; source: string; note?: string
  status: 'pending' | 'filled' | 'rejected' | 'expired' | 'canceled'; fillDate?: string; fillPrice?: number; amount?: number; fee?: number; reason?: string
  reviewTags?: string; reviewNote?: string
}
export type SimJournalGroup = { label: string; fills: number; sales: number; pnl: number; avgPnl: Num; winRate: Num }
export type SimJournalStats = { tags: SimJournalGroup[]; holds: SimJournalGroup[]; months: SimJournalGroup[] }
export type SimPosition = { code: string; kind: string; qty: number; cost: number; price: number; priceDate: string; value: number; pnl: number }
export type SimStats = {
  totalRet: number; cagr: Num; vol: Num; maxDD: number; sharpe: Num; benchRet: Num; excessRet: Num; filledOrders: number; tradingDays: number
}
export type SimView = {
  account: SimAccount
  state: { cash: number; positions: SimPosition[] | null; equity: number; realized: number; fees: number; curve: { date: string; equity: number; cash: number }[] | null; asOf: string }
  stats?: SimStats
  orders: SimOrder[]
  bench: number[] | null
  names: Record<string, string>
  cutoff: string
}
export type SimOrderInput = { code: string; side: 'buy' | 'sell'; qty: number; note?: string }
export type SimStrategyInput = { strategyId: number } | { spec: CustomSpec | { rotation: RotationSpec } }
export type SimStrategyPreview = { plan: SimPlan['plan']; date: string; confirm: string }
export type SimPlan = {
  plan: { targets: { Code: string; Kind: string; Weight: number }[]; orders: SimOrderInput[]; note: string }
  strategy: { date: string; tier: string; base: number; overlay: number; weight: number; lastSignal?: string } | null
  names?: Record<string, string>
}
export type SimProposal = {
  id: number; strategyId: number; signalDate: string; mode: SimFollowMode; status: 'pending' | 'submitted' | 'rejected' | 'superseded' | 'dismissed' | 'no_orders'
  plan: SimPlan['plan']; reason?: string
}
export type SimAttribution = {
  asOf: string; equity: number; initialCash: number
  items: { code: string; kind: string; realized: number; unrealized: number; commission: number; stampDuty: number; sales: number; winRate: Num; avgHoldDays: Num; contribution: Num }[]
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

let onUnauthorized: () => void = () => {}
export function setUnauthorizedHandler(f: () => void) {
  onUnauthorized = f
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal, headers?: Record<string, string>): Promise<T> {
  const rawBody = typeof body === 'string'
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    signal,
    headers: body === undefined ? undefined : headers ?? { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : rawBody ? body : JSON.stringify(body),
  })
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    if (res.status === 401 && path !== '/api/auth/login') onUnauthorized()
    throw new ApiError(res.status, data?.error ?? `HTTP ${res.status}`)
  }
  return data as T
}

// ---- 加密货币与预测市场 ----

export type Kline = { t: number; o: number; h: number; l: number; c: number; v: number; q: number } // t 为 UTC 毫秒
export type SyncStatus = { running: boolean; lastRun?: string; errors: number; log: string[]; every: string }
export type KlineCoverage = { symbol: string; interval: string; first: number; last: number; count: number; source: string }
export type CryptoState =
  | { configured: false }
  | { configured: true; symbols: string[]; intervals: string[]; status: SyncStatus; coverage: KlineCoverage[] }
export type CryptoTick = { symbol: string; price: number; source: string; time: string; pct24h?: number }
export type CryptoTickerSnapshot = { symbol: string; points: { t: number; price: number }[]; tick: CryptoTick | null }
export type CryptoDirection = 'up' | 'down' | 'flat' | 'unavailable'
export type CryptoResonance = { periods: { interval: string; trend: CryptoDirection; rsi: Num; macd: CryptoDirection; asOf: number }[]; up: number; down: number; ready: number }
export type CryptoFunding = { source: string; rate: number; annual: Num; hours: number }

export type PMMarket = {
  conditionId: string; slug: string; question: string; groupTitle?: string
  outcomes: string[]; tokens: string[]; prices: number[]
  bestBid: number; bestAsk: number; lastPrice: number; volume: number; volume24h: number; liquidity: number
  start: string; end: string; closed: boolean; accepting: boolean; tickSize: number; minSize: number
  feeType?: string; winner: number; resolution?: string
  feeRate?: number; feeExp?: number // 吃单手续费 = 股数 × feeRate × (p(1−p))^feeExp
}
export type PMEvent = {
  id: string; slug: string; title: string; series?: string; tags: string[]; start: string; end: string
  closed: boolean; negRisk: boolean; volume: number; volume24h: number; liquidity: number; markets: PMMarket[]
  priceToBeat?: number // 短期涨跌盘起始价（结束后才公布；-1 为没有）
}
export type PMSeriesStats = { series: string; events: number; closed: number; first: number; last: number; withHistory: number; resolved: number; firstWins: number }
export type PMState =
  | { configured: false }
  | { configured: true; source: string; series: string[]; status: SyncStatus; stats: PMSeriesStats[]; watched: PMEvent[]; book: PMBookState; shadow?: PMShadowStatus }
export type PMBookTarget = { series: string; slug: string; token: string; symbol?: string; start: string; end: string; conditionId: string; feeRate?: number }
export type PMBookState =
  | { configured: false }
  | { configured: true
      status: { running: boolean; every: string; targets: PMBookTarget[]; ticks: number; books: number; spots: number; lastRun?: string; errors: number; lastErr?: string; errAt?: string; wsEnabled?: boolean; wsSpotOk?: boolean; wsBookOk?: boolean }
      stats: { books: number; tokens: number; spots: number; first: number; last: number } }
export type BookSnap = { t: number; bids: BookLevel[]; asks: BookLevel[] }
export type PMEval = {
  target: PMBookTarget; ok: boolean; reason?: string; p: number; normalP?: number; z?: number; df?: number
  bidUp: number; askUp: number; askDn: number; feeUp?: number; feeDn?: number
  edgeUp: number; edgeDn: number; k: number; kSrc: string; kErrBp?: number; endErrBp?: number; spot: number; sdBp: number; tau: number; at: string
}
export type PMShadowStatus = {
  strategy: string; minEdge: number; df?: number; distribution?: string; volMode?: string
  evals: PMEval[] | null; signals: number; basis: Record<string, number>; basisN: Record<string, number>
  sigma: Record<string, number>; basisErr: Record<string, number>; ptbLag: number; lastTick?: string; lastErr?: string; errAt?: string
}
export type PMSignal = {
  id: number; t: number; strategy: string; slug: string; conditionId: string; outcome: number; p: number; ask: number; askSize: number
  feeRate: number; edge: number; k: number; kSrc: string; sdBp: number; tau: number; spot: number; basis: number; winner: number
}
export type PMBucketStat = {
  key: string; n: number; resolved: number; wins: number; winRate: number
  avgModelP: number; avgAsk: number; avgEdge: number; brier: number; theoreticalPnL: number
}
export type PMCalibBin = { label: string; n: number; meanP: number; actualRate: number; gap: number }
export type PMReplayTrade = {
  id: number; t: number; slug: string; series: string; outcome: number; kSrc: string; tau: number
  p: number; signalAsk: number; fillAvg: number; slippage: number; shares: number; gross: number; fee: number
  pnl: number; won: boolean; status: string; skipReason: string; bookSource: string
}
export type PMEvalConfig = {
  days?: number; minEdge: number; askMin?: number; askMax?: number; kSrc: string; series: string; firstPerMarket: boolean
  execMode: 'taker' | 'maker'; makerOffset?: number
  delayMs: number; heartbeatMs: number; clusterMin: number; initialCash: number
  sizing: 'fixed' | 'kelly'; orderUsd: number; kellyFrac: number; maxAssetUsd: number; useFairLimit: boolean
}
export type PMEvalReport = {
  config: PMEvalConfig; rawSignals: number; filteredSignals: number; uniqueMarkets: number; clusters: number
  overall: PMBucketStat; byKSrc: PMBucketStat[]; bySeries: PMBucketStat[]; byTau: PMBucketStat[]
  byEdge: PMBucketStat[]; byAsk: PMBucketStat[]
  calibration: PMCalibBin[]
  replay: {
    executed: number; wins: number; losses: number; winRate: number
    skippedStale: number; skippedNoBook: number; skippedRisk: number; skippedNoFill: number
    initialCash: number; finalEquity: number; netPnl: number; totalGross: number; totalFees: number
    roiOnVolume: number; maxDD: number; avgSlippage: number; clusters: number; clusterWinRate: number; clusterSharpe: number
    curve: { t: number; equity: number; cumPnl: number; trades: number }[]
    trades: PMReplayTrade[]
  }
}

export type PricePoint = { t: number; p: number }
export type BookLevel = { price: number; size: number }
export type Book = { token: string; time: string; bids: BookLevel[]; asks: BookLevel[] }

// ---- 预测市场模拟盘 ----
export type PMSimParams = { maxOrderUsd: number; maxDailyUsd: number; maxMarketUsd: number; maxAssetUsd?: number; halted: boolean }
export type PMArbLeg = { conditionId: string; question: string; outcome: string; bestAsk: number; avgAsk: number; askSize: number; feeRate: number }
export type PMArbOpp = {
  kind: 'binary' | 'negrisk'; slug: string; title: string; series?: string; shares: number
  rawSumAsk: number; totalCost: number; payout: number; netProfit: number; netPerUnit: number; roi: number; legs: PMArbLeg[]
}
export type PMArbHit = {
  at: string; kind: 'binary' | 'negrisk'; slug: string; title: string; shares: number
  rawSumAsk: number; netPerUnit: number; netProfit: number
}
export type PMArbResp = {
  scannedEvents: number; scannedTokens: number; targetShares: number; discover?: boolean
  at: string; opportunities: PMArbOpp[]; positiveCount?: number; history?: PMArbHit[]
}
export type PMWhale = { address: string; label: string; note?: string; createdAt?: string }
export type PMTrade = {
  wallet: string; name?: string; whaleLabel?: string; side: string; tokenId: string; conditionId: string
  size: number; price: number; usdc: number; timestamp: number; title: string; slug: string; eventSlug: string; outcome: string; txHash?: string
}
export type PMExecConfig = {
  mode: 'shadow' | 'hitl' | 'auto_sim'; accountId: number; sizing: 'fixed' | 'kelly'; orderUsd: number
  kellyFrac: number; kSrc: string; minEdge: number; ttlSec: number; notify: boolean
}
export type PMProposal = {
  id: number; createdAt: number; expiresAt: number; strategy: string; slug: string; conditionId: string
  outcome: number; p: number; ask: number; edge: number; suggestedUsd: number; kSrc: string; tau: number
  status: 'pending' | 'approved' | 'rejected' | 'expired'; accountId: number; orderId?: number; reason?: string
}
export type PMFill = { shares: number; gross: number; fee: number; levels: BookLevel[] | null }
export type PMOrder = {
  id: number; account: number; time: string; slug: string; conditionId: string; token: string; outcome: number; outcomeName: string
  question: string; side: 'buy' | 'sell'; reqShares?: number; reqAmount?: number; limit?: number; source: string
  status: 'filled' | 'partial' | 'rejected'; reason?: string; fill: PMFill; bookTime?: string
}
export type PMPosition = {
  conditionId: string; slug: string; question: string; token: string; outcome: number; outcomeName: string
  shares: number; cost: number; end: string; settled: boolean; payout?: number; mark?: number
}
export type PMSimAccount = { id: number; name: string; cash: number; params: PMSimParams; note: string; createdAt: string }
export type PMAccountView = {
  account: PMSimAccount
  state: { cash: number; positions: PMPosition[] | null; realized: number; fees: number; volume: number; orders: number }
  equity: number; unrealized: number; orders: PMOrder[] | null; globalHalt: boolean
}
export type PMOrderReq = {
  account: number; slug: string; conditionId?: string; outcome: number; side: 'buy' | 'sell'
  shares?: number; amount?: number; limit?: number; dryRun?: boolean
}

export const api = {
  authStatus: () => request<{ initialized: boolean; authenticated: boolean }>('GET', '/api/auth/status'),
  authSetup: (password: string) => request<{ ok: boolean }>('POST', '/api/auth/setup', { password }),
  changePassword: (oldPassword: string, newPassword: string) =>
    request<{ ok: boolean }>('POST', '/api/auth/password', { oldPassword, newPassword }),
  appConfig: () => request<AppConfigResp>('GET', '/api/config'),
  saveAppConfig: (cfg: AppConfig, confirmPublic = false) =>
    request<{ ok: boolean; config: AppConfig; hotApplied?: string[]; restartRequired?: boolean }>('PUT', '/api/config', { ...cfg, confirmPublic }),
  resetAppConfig: () => request<{ ok: boolean; config: AppConfig; restartRequired?: boolean }>('POST', '/api/config/reset'),
  testProxy: (httpProxy: string, targetUrl = '') =>
    request<{ ok: boolean; elapsedMs: number; status?: number; error?: string; target: string }>('POST', '/api/config/test-proxy', { httpProxy, targetUrl }),
  me: () => request<{ ok: boolean }>('GET', '/api/auth/me'),
  login: (password: string) => request<{ ok: boolean }>('POST', '/api/auth/login', { password }),
  logout: () => request<{ ok: boolean }>('POST', '/api/auth/logout'),
  metrics: () => request<Metric[]>('GET', '/api/metrics'),
  saveMetricRoute: (metric: string, sources: string[]) =>
    request<{ ok: boolean; route: string[] }>('PUT', '/api/metrics/route', { metric, sources }),
  series: (metric: string, source = '') =>
    request<Series>('GET', `/api/series?metric=${encodeURIComponent(metric)}&source=${encodeURIComponent(source)}`),
  startSync: (full: boolean, coreOnly = false) => request<JobStatus>('POST', '/api/jobs/sync', { full, coreOnly }),
  startSyncFast: (signal?: AbortSignal) => request<JobStatus>('POST', '/api/jobs/sync', { fast: true }, signal),
  stockStats: () =>
    request<{ stats: { stocks: number; withBars: number; delisted: number; funds: number; first: string; last: string }; source: string }>('GET', '/api/stocks/stats'),
  startBreadth: (full: boolean) => request<JobStatus>('POST', '/api/jobs/breadth', { full }),
  currentJob: (signal?: AbortSignal) => request<JobStatus | null>('GET', '/api/jobs/current', undefined, signal),
  cancelJob: (id: number) => request<{ ok: boolean }>('POST', '/api/jobs/cancel', { id }),
  overview: () => request<Overview>('GET', '/api/overview'),
  modelHealth: () => request<ModelHealth>('GET', '/api/model/health'),
  radar: (refresh = false, signal?: AbortSignal) => request<RadarResp>('GET', `/api/radar${refresh ? '?refresh=1' : ''}`, undefined, signal),
  erpHistory: (code: string) => request<ERPHistory>('GET', `/api/erp/history?code=${encodeURIComponent(code)}`),
  scores: (from = '', to = '') =>
    request<ScoreSeries>('GET', `/api/scores?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`),
  indicesHistory: (codes: string[], from = '') =>
    request<{
      catalog: { code: string; market: string; name: string; short: string; color: string }[]
      series: Record<string, Record<string, number>>
      sources: Record<string, string>
    }>('GET', `/api/indices/history?codes=${encodeURIComponent(codes.join(','))}&from=${encodeURIComponent(from)}`),
  globalMarketHistory: (codes: string[], from: string) => request<{
    series: Record<string, Record<string, number>>; sources: Record<string, string>; errors: Record<string, string>
  }>('GET', `/api/markets/history?codes=${encodeURIComponent(codes.join(','))}&from=${encodeURIComponent(from)}`),
  signals: () => request<SignalsResp>('GET', '/api/signals'),
  params: () => request<ParamsResp>('GET', '/api/params'),
  saveParams: (name: string, params: FullParams, activate: boolean) =>
    request<{ version: string }>('POST', '/api/params', { name, params, activate }),
  deleteParams: (version: string) =>
    request<{ ok: boolean }>('DELETE', `/api/params/${encodeURIComponent(version)}`),
  backtest: (params: FullParams | null, config: Pick<BtConfig, 'from' | 'split' | 'costBps' | 'execLag' | 'riskFree' | 'cashYield' | 'cashRate' | 'benchmark'>) =>
    request<BacktestResp>('POST', '/api/backtest', { params: params ?? undefined, config }),
  robust: (params: FullParams | null, config: Pick<BtConfig, 'from' | 'split' | 'costBps' | 'execLag' | 'riskFree' | 'cashYield' | 'cashRate' | 'benchmark'>) =>
    request<RobustResp>('POST', '/api/backtest/robust', { params: params ?? undefined, config }),
  ablation: (params: FullParams | null, config: Pick<BtConfig, 'from' | 'split' | 'costBps' | 'execLag' | 'riskFree' | 'cashYield' | 'cashRate' | 'benchmark'>) =>
    request<AblationResp>('POST', '/api/backtest/ablation', { params: params ?? undefined, config }),
  temperatureLab: (body: Record<string, unknown>, signal?: AbortSignal) => request<TemperatureLabResp>('POST', '/api/backtest/temperature-lab', body, signal),
  factorResearch: (from = '', to = '') => request<FactorResearchResp>('GET', `/api/screener/factor-research?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`),
  customStrategies: (signal?: AbortSignal) =>
    request<{ items: CustomStrategyItem[]; templates: CustomStrategyTemplate[]; plugins: { name: string; label: string }[]; indices: StrategyIndex[] }>('GET', '/api/custom-strategies', undefined, signal),
  rotationBacktest: (spec: RotationSpec) => request<RotationResult>('POST', '/api/backtest/rotation', spec),
  comboBacktest: (spec: ComboRun) => request<ComboResult>('POST', '/api/backtest/combo', spec),
  saveCustomStrategy: (body: { id?: number; name: string; description?: string; spec: CustomSpec | { rotation: RotationSpec } }) =>
    body.id
      ? request<{ id: number }>('PUT', `/api/custom-strategies/${body.id}`, body)
      : request<{ id: number }>('POST', '/api/custom-strategies', body),
  deleteCustomStrategy: (id: number) => request<{ ok: boolean }>('DELETE', `/api/custom-strategies/${id}`),
  setStrategyWatch: (id: number, enabled: boolean) => request<{ enabled: boolean }>('PATCH', `/api/custom-strategies/${id}/watch`, { enabled }),
  runCustomBacktest: (spec: CustomSpec, signal?: AbortSignal) =>
    request<{ result: CustomBacktestResult; elapsedMs: number }>('POST', '/api/backtest/custom', spec, signal),
  scanCustomBacktest: (spec: CustomSpec, axes: ScanAxis[]) => request<ScanResult>('POST', '/api/backtest/custom/scan', { spec, axes }),
  strategyDiagnostics: (spec: CustomSpec | { rotation: RotationSpec }, config: DiagnosticsConfig) =>
    request<StrategyDiagnosticsResult>('POST', '/api/backtest/custom/diagnostics', { spec, config }),
  draftStrategy: (text: string, model: boolean) => request<StrategyDraft>('POST', '/api/ai/strategy-draft', { text, model }),
  researchBrief: (model: boolean) => request<ResearchBrief>('POST', '/api/ai/research-brief', { model }),
  researchBriefs: (limit = 30) => request<{ items: ResearchBrief[] }>('GET', `/api/ai/research-briefs?limit=${limit}`),
  funds: () => request<{ watched: WatchedFund[]; infoCount: number; configured: boolean }>('GET', '/api/funds'),
  searchFunds: (q: string) => request<FundInfo[]>('GET', `/api/funds/search?q=${encodeURIComponent(q)}`),
  watchFund: (code: string) => request<{ ok: boolean }>('POST', '/api/funds/watch', { code }),
  unwatchFund: (code: string) => request<{ ok: boolean }>('DELETE', `/api/funds/watch/${encodeURIComponent(code)}`),
  fundNAV: (code: string, signal?: AbortSignal) => request<FundNAV[]>('GET', `/api/funds/${encodeURIComponent(code)}/nav`, undefined, signal),
  startFunds: () => request<JobStatus>('POST', '/api/jobs/funds'),
  jobs: () => request<JobRun[]>('GET', '/api/jobs'),
  quality: () => request<QualityReport>('GET', '/api/quality'),
  startCrossCheck: (codes: string[]) => request<JobStatus>('POST', '/api/jobs/crosscheck', { codes }),
  startExtBackfill: () => request<JobStatus>('POST', '/api/jobs/ext-backfill'),
  startGapFill: (source: string, codes: string[]) => request<JobStatus>('POST', '/api/jobs/gapfill', { source, codes }),
  searchSecurities: (q: string, signal?: AbortSignal) => request<{ items: SecurityHit[]; names: number }>('GET', `/api/securities/search?q=${encodeURIComponent(q)}`, undefined, signal),
  priceAlerts: () => request<PriceAlert[]>('GET', '/api/alerts'),
  savePriceAlert: (data: PriceAlertInput, id?: number) => request<PriceAlert>(id ? 'PUT' : 'POST', id ? `/api/alerts/${id}` : '/api/alerts', data),
  deletePriceAlert: (id: number) => request<{ ok: boolean }>('DELETE', `/api/alerts/${id}`),
  priceAlertLogs: (limit = 50) => request<PriceAlertLog[]>('GET', `/api/alerts/logs?limit=${limit}`),
  compositeAlerts: () => request<CompositeAlert[]>('GET', '/api/alerts/composite'),
  saveCompositeAlert: (data: Omit<CompositeAlert, 'id' | 'createdAt' | 'lastTriggeredAt'>, id?: number) => request<CompositeAlert>(id ? 'PUT' : 'POST', id ? `/api/alerts/composite/${id}` : '/api/alerts/composite', data),
  deleteCompositeAlert: (id: number) => request<{ ok: boolean }>('DELETE', `/api/alerts/composite/${id}`),
  eventCalendar: (from?: string, to?: string) => request<{ from: string; to: string; source: string; fallback: string; items: CalendarEvent[] }>('GET', `/api/calendar/events${from && to ? `?from=${Math.floor(new Date(from).getTime() / 1000)}&to=${Math.floor(new Date(to).getTime() / 1000)}` : ''}`),
  importCorporateEvents: (csv: string) => request<{ imported: number }>('POST', '/api/calendar/import', csv, undefined, { 'Content-Type': 'text/csv' }),
  industryAttribution: (portfolio?: number) => request<IndustryAttribution>('GET', `/api/industry/attribution${portfolio ? `?portfolio=${portfolio}` : ''}`),
  securitySeries: (kind: string, code: string, opts?: { before?: string; refresh?: boolean; from?: string; local?: boolean }) => {
    const q = new URLSearchParams()
    if (opts?.before) q.set('before', opts.before)
    if (opts?.refresh) q.set('refresh', '1')
    if (opts?.from) q.set('from', opts.from)
    if (opts?.local) q.set('local', '1')
    const qs = q.toString()
    return request<SecuritySeries>('GET', `/api/securities/${kind}/${encodeURIComponent(code)}/series${qs ? `?${qs}` : ''}`)
  },
  securityQuote: (kind: string, code: string) =>
    request<LiveQuote>('GET', `/api/securities/${encodeURIComponent(kind)}/${encodeURIComponent(code)}/quote`),
  securityIntraday: (kind: string, code: string, interval: string, offset = 0, limit = 320) =>
    request<IntradayResp>(
      'GET',
      `/api/securities/${encodeURIComponent(kind)}/${encodeURIComponent(code)}/intraday?interval=${encodeURIComponent(interval)}&offset=${offset}&limit=${limit}`,
    ),
  startNames: () => request<JobStatus>('POST', '/api/jobs/names'),
  portfolios: () => request<PortfolioData[]>('GET', '/api/portfolios'),
  savePortfolio: (p: PortfolioData) => (p.id ? request<PortfolioData>('PUT', `/api/portfolios/${p.id}`, p) : request<PortfolioData>('POST', '/api/portfolios', p)),
  deletePortfolio: (id: number) => request<{ ok: boolean }>('DELETE', `/api/portfolios/${id}`),
  analyzePortfolio: (id: number, rebalance = 'none', dca = 0) =>
    request<PortfolioAnalysis>('GET', `/api/portfolios/${id}/analysis?rebalance=${encodeURIComponent(rebalance)}&dca=${dca}`),
  tryPortfolioWeights: (id: number, weights: Record<string, number>, rebalance = 'none', dca = 0) =>
    request<PortfolioAnalysis>('POST', `/api/portfolios/${id}/analysis?rebalance=${encodeURIComponent(rebalance)}&dca=${dca}`, { weights }),
  advancedPortfolio: (id: number, maxWeight: number) => request<PortfolioAdvanced>('GET', `/api/portfolios/${id}/advanced?maxWeight=${maxWeight}`),
  syncFundamentals: (from = '') => request<JobStatus>('POST', '/api/screener/sync-fundamentals', { from }),
  screener: (params: Record<string, string>) =>
    request<ScreenerResp>('GET', `/api/screener?${new URLSearchParams(params).toString()}`),
  screenerPresets: () => request<{ items: ScreenerPreset[] }>('GET', '/api/screener/presets'),
  saveScreenerPreset: (name: string, filtersJson: string) =>
    request<ScreenerPreset>('POST', '/api/screener/presets', { name, filtersJson }),
  deleteScreenerPreset: (id: number) => request<{ ok: boolean }>('DELETE', `/api/screener/presets/${id}`),
  sectorETFs: () => request<{ asOf: string; items: SectorETFRow[]; elapsedMs: number }>('GET', '/api/sector-etfs'),
  marketBreadth: () => request<MarketBreadth>('GET', '/api/market/breadth-detail'),
  styleCompass: () => request<{ groups: StyleGroup[] }>('GET', '/api/market/style-compass'),
  dataFreshness: () => request<FreshnessReport>('GET', '/api/data/freshness'),
  sourceHealth: () => request<{ scope: string; items: SourceHealth[] }>('GET', '/api/data/source-health'),
  importWorkspace: (mode: 'preview' | 'merge', workspace: unknown, selection: WorkspaceGroup[], confirm?: string) =>
    request<WorkspaceImportReport>('POST', '/api/workspace/import', { mode, workspace, selection, confirm }),
  saveFreshnessSettings: (patch: Partial<FreshnessSettings>) => request<FreshnessSettings>('PUT', '/api/data/freshness/settings', patch),
  startIndexWarmup: (scope: 'cn-indices' | 'global-indices') => request<JobStatus>('POST', `/api/data/freshness/${scope}/sync`, {}),
  stockWatch: () => request<{ kind: 'stock' | 'fund' | 'ofund'; code: string; name: string }[]>('GET', '/api/stocks/watch'),
  watchStocks: (items: Pick<ScreenerRow, 'kind' | 'code'>[]) => request<{ added: number }>('POST', '/api/stocks/watch/bulk', items),
  watchStock: (kind: string, code: string) => request<{ ok: boolean }>('POST', '/api/stocks/watch', { kind, code }),
  unwatchStock: (kind: string, code: string) => request<{ ok: boolean }>('DELETE', `/api/stocks/watch/${encodeURIComponent(kind)}/${encodeURIComponent(code)}`),
  securityFills: (kind: string, code: string) =>
    request<{ id: number; accountId: number; accountName: string; side: 'buy' | 'sell'; fillDate: string; fillPrice: number; qty: number; amount: number; note?: string }[]>(
      'GET',
      `/api/securities/${encodeURIComponent(kind)}/${encodeURIComponent(code)}/fills`,
    ),
  pmEventMarkers: (slug: string, signal?: AbortSignal) =>
    request<{
      signals: PMSignal[]
      orders: { id: number; accountName: string; time: string; outcome: number; outcomeName: string; side: string; shares: number; gross: number; avgPrice: number }[]
    }>('GET', `/api/pm/events/${encodeURIComponent(slug)}/markers`, undefined, signal),
  notes: (target = '', limit = 50) =>
    request<ResearchNote[]>('GET', `/api/notes?target=${encodeURIComponent(target)}&limit=${limit}`),
  saveNote: (n: { id?: number; target: string; title: string; content: string; tags: string }) =>
    n.id ? request<ResearchNote>('PUT', `/api/notes/${n.id}`, n) : request<ResearchNote>('POST', '/api/notes', n),
  deleteNote: (id: number) => request<{ ok: boolean }>('DELETE', `/api/notes/${id}`),
  simAccounts: () => request<{ accounts: SimAccount[]; defaults: SimParams }>('GET', '/api/sim/accounts'),
  createSimAccount: (a: { name: string; cash: number; start: string; params: SimParams }) => request<{ id: number }>('POST', '/api/sim/accounts', a),
  simAccount: (id: number, signal?: AbortSignal) => request<SimView>('GET', `/api/sim/accounts/${id}`, undefined, signal),
  deleteSimAccount: (id: number) => request<{ ok: boolean }>('DELETE', `/api/sim/accounts/${id}`),
  setSimFollow: (id: number, strategyId: number, mode: SimFollowMode) => request<{ ok: boolean }>('PUT', `/api/sim/accounts/${id}/follow`, { strategyId, mode }),
  simProposals: (id: number) => request<SimProposal[]>('GET', `/api/sim/accounts/${id}/proposals`),
  approveSimProposal: (id: number, proposal: number) => request<{ ids: number[] }>('POST', `/api/sim/accounts/${id}/proposals/${proposal}/approve`, {}),
  dismissSimProposal: (id: number, proposal: number) => request<{ ok: boolean }>('POST', `/api/sim/accounts/${id}/proposals/${proposal}/dismiss`, {}),
  simAttribution: (id: number) => request<SimAttribution>('GET', `/api/sim/accounts/${id}/attribution`),
  simJournal: (id: number) => request<SimJournalStats>('GET', `/api/sim/accounts/${id}/journal-stats`),
  updateSimReview: (id: number, orderId: number, review: { tags: string[]; note: string }) => request<void>('PATCH', `/api/sim/accounts/${id}/orders/${orderId}/review`, review),
  placeSimOrders: (id: number, source: string, orders: SimOrderInput[]) => request<{ ids: number[] }>('POST', `/api/sim/accounts/${id}/orders`, { source, orders }),
  cancelSimOrder: (id: number, oid: number) => request<{ ok: boolean }>('POST', `/api/sim/accounts/${id}/orders/${oid}/cancel`),
  planSimRebalance: (id: number, body: { portfolioId?: number; strategyCode?: string; useThermometer?: boolean }) =>
    request<SimPlan>('POST', `/api/sim/accounts/${id}/rebalance`, body),
  previewSimStrategy: (id: number, body: SimStrategyInput) => request<SimStrategyPreview>('POST', `/api/sim/accounts/${id}/from-strategy`, body),
  confirmSimStrategy: (id: number, body: SimStrategyInput, confirm: string) => request<{ ids: number[] }>('POST', `/api/sim/accounts/${id}/from-strategy`, { ...body, confirm }),
  pluginsCatalog: () => request<PluginsCatalogResp>('GET', '/api/plugins'),
  installPlugin: (sourceId: string, id: string, password: string) =>
    request<{ ok: boolean }>('POST', '/api/plugins/install', { sourceId, id, password }),
  uninstallPlugin: (kind: string, name: string) =>
    request<{ ok: boolean }>('DELETE', `/api/plugins/${encodeURIComponent(kind)}/${encodeURIComponent(name)}`),
  savePlugin: (kind: string, name: string, body: { enabled: boolean; config: Record<string, string> }) =>
    request<{ ok: boolean }>('PUT', `/api/plugins/${encodeURIComponent(kind)}/${encodeURIComponent(name)}`, body),
  testPlugin: (kind: string, name: string) =>
    request<{ target: string; count: number; elapsedMs: number; last?: unknown; error?: string }>('POST', `/api/plugins/${kind}/${name}/test`),
  addPluginSource: (name: string, url: string) =>
    request<PluginSource>('POST', '/api/plugins/sources', { name, url }),
  refreshPluginSources: (id = '') =>
    request<{ ok: boolean }>('POST', '/api/plugins/sources/refresh', { id }),
  removePluginSource: (id: string) =>
    request<{ ok: boolean }>('DELETE', `/api/plugins/sources/${encodeURIComponent(id)}`),
  uiModules: () => request<Record<string, boolean>>('GET', '/api/modules'),
  saveUIModules: (modules: Record<string, boolean>) =>
    request<Record<string, boolean>>('PUT', '/api/modules', modules),
  notify: () => request<NotifyState>('GET', '/api/notify'),
  saveNotifySettings: (body: { signals?: boolean; daily?: boolean; dailyBrief?: boolean; dailyBriefModel?: boolean; weekly?: boolean; opsAlerts?: boolean; scheduleStart?: string; scheduleDeadline?: string }) =>
    request<NotifyState>('POST', '/api/notify/settings', body),
  sendDailyTest: () =>
    request<{ results: { id: number; name: string; kind: string; error?: string }[] }>('POST', '/api/notify/daily-test'),
  storageState: () =>
    request<{ engineStats: EngineStats; tickStats: { books: number; tokens: number; spots: number; first: number; last: number }; migrationBackups: { name: string; bytes: number }[] }>('GET', '/api/storage'),
  cleanupMigrationBackups: (names: string[]) =>
    request<{ deleted: string[]; failed: string[]; bytes: number }>('POST', '/api/storage/cleanup-backups', { names }),
  compactStorage: () =>
    request<{ report: { beforeBytes: number; afterBytes: number; savedBytes: number; elapsedMs: number }; engineStats: EngineStats }>('POST', '/api/storage/compact'),
  pruneTickHistory: (keepDays: number) =>
    request<{ deleted: number; engineStats: EngineStats; tickStats: { books: number; tokens: number; spots: number; first: number; last: number } }>('POST', '/api/storage/prune-tick', { keepDays }),
  exportParquetSnapshot: (label = '') =>
    request<{ snapshot: SnapshotInfo; engineStats: EngineStats }>('POST', '/api/storage/snapshots/export', { label }),
  importParquetSnapshot: (name: string) =>
    request<{ imported: Record<string, number>; engineStats: EngineStats }>('POST', '/api/storage/snapshots/import', { name }),
  deleteSnapshot: (name: string) =>
    request<{ engineStats: EngineStats }>('DELETE', `/api/storage/snapshots/${encodeURIComponent(name)}`),
  audits: (action = '', limit = 100) =>
    request<AuditEntry[]>('GET', `/api/audit?action=${encodeURIComponent(action)}&limit=${limit}`),
  saveChannel: (id: number, c: ChannelInput) =>
    id ? request<NotifyChannel>('PUT', `/api/notify/channels/${id}`, c) : request<NotifyChannel>('POST', '/api/notify/channels', c),
  deleteChannel: (id: number) => request<{ ok: boolean }>('DELETE', `/api/notify/channels/${id}`),
  testChannel: (id: number) => request<{ id: number; name: string; error?: string }>('POST', `/api/notify/channels/${id}/test`),
  crypto: (signal?: AbortSignal) => request<CryptoState>('GET', '/api/crypto', undefined, signal),
  cryptoKlines: (symbol: string, interval: string, to = 0, limit = 1500, live = false) =>
    request<{ klines: Kline[]; more: boolean }>(
      'GET',
      `/api/crypto/klines?symbol=${encodeURIComponent(symbol)}&interval=${encodeURIComponent(interval)}&to=${to}&limit=${limit}${live ? '&live=1' : ''}`,
    ),
  cryptoPrice: (symbol: string) => request<CryptoTick>('GET', `/api/crypto/price?symbol=${encodeURIComponent(symbol)}`),
  cryptoTickers: () => request<{ items: CryptoTickerSnapshot[] }>('GET', '/api/crypto/tickers'),
  cryptoResonance: (symbol: string) => request<CryptoResonance>('GET', `/api/crypto/resonance?symbol=${encodeURIComponent(symbol)}`),
  cryptoFunding: (symbol: string) => request<{ funding: CryptoFunding | null }>('GET', `/api/crypto/funding?symbol=${encodeURIComponent(symbol)}`),
  syncCrypto: () => request<{ ok: boolean }>('POST', '/api/crypto/sync'),
  pm: () => request<PMState>('GET', '/api/pm'),
  pmEvents: (series: string, state: 'upcoming' | 'closed', limit = 50, before = 0) =>
    request<PMEvent[]>('GET', `/api/pm/events?series=${encodeURIComponent(series)}&state=${state}&limit=${limit}&before=${before}`),
  pmEvent: (slug: string, signal?: AbortSignal) => request<{ event: PMEvent; watched: boolean }>('GET', `/api/pm/events/${encodeURIComponent(slug)}`, undefined, signal),
  pmSearch: (q: string) => request<PMEvent[]>('GET', `/api/pm/search?q=${encodeURIComponent(q)}`),
  pmPrices: (token: string, from = 0, to = 0, fidelity = 0, signal?: AbortSignal) =>
    request<{ points: PricePoint[]; source: string }>('GET', `/api/pm/prices?token=${encodeURIComponent(token)}&from=${from}&to=${to}&fidelity=${fidelity}`, undefined, signal),
  pmSignals: (since = 0) => request<PMSignal[]>('GET', `/api/pm/signals?since=${since}`),
  pmEval: (cfg: Partial<PMEvalConfig>) => request<{ report: PMEvalReport; elapsedMs: number }>('POST', '/api/pm/eval', cfg),
  pmArb: (shares = 50, discover = true, cached = false) =>
    request<PMArbResp>('GET', `/api/pm/arb?shares=${shares}&discover=${discover ? 1 : 0}&cached=${cached ? 1 : 0}`),
  pmWhales: () => request<PMWhale[]>('GET', '/api/pm/whales'),
  pmWhaleSave: (w: { address: string; label?: string; note?: string }) => request<{ ok: boolean }>('POST', '/api/pm/whales', w),
  pmWhaleDelete: (addr: string) => request<{ ok: boolean }>('DELETE', `/api/pm/whales/${encodeURIComponent(addr)}`),
  pmTrades: (params: { user?: string; cond?: string; minUsd?: number; limit?: number } = {}) => {
    const q = new URLSearchParams()
    if (params.user) q.set('user', params.user)
    if (params.cond) q.set('cond', params.cond)
    if (params.minUsd) q.set('minUsd', String(params.minUsd))
    if (params.limit) q.set('limit', String(params.limit))
    return request<PMTrade[]>('GET', `/api/pm/trades?${q.toString()}`)
  },
  pmExec: () => request<PMExecConfig>('GET', '/api/pm/exec'),
  pmExecSave: (cfg: PMExecConfig) => request<PMExecConfig>('POST', '/api/pm/exec', cfg),
  pmProposals: () => request<PMProposal[]>('GET', '/api/pm/proposals'),
  pmProposalApprove: (id: number, body: { accountId?: number; amount?: number }) =>
    request<{ order: PMOrder }>('POST', `/api/pm/proposals/${id}/approve`, body),
  pmProposalReject: (id: number) => request<{ ok: boolean }>('POST', `/api/pm/proposals/${id}/reject`),
  pmBooks: (token: string, from = 0, to = 0, signal?: AbortSignal) => request<BookSnap[]>('GET', `/api/pm/books?token=${encodeURIComponent(token)}&from=${from}&to=${to}`, undefined, signal),
  pmBook: (token: string, signal?: AbortSignal) => request<Book>('GET', `/api/pm/book?token=${encodeURIComponent(token)}`, undefined, signal),
  pmWatch: (slug: string) => request<{ ok: boolean }>('POST', '/api/pm/watch', { slug }),
  pmUnwatch: (slug: string) => request<{ ok: boolean }>('DELETE', `/api/pm/watch/${encodeURIComponent(slug)}`),
  syncPM: () => request<{ ok: boolean }>('POST', '/api/pm/sync'),
  pmSim: () => request<{ accounts: PMAccountView[]; globalHalt: boolean; defaults: PMSimParams }>('GET', '/api/pm/sim'),
  pmSimCreate: (name: string, cash: number, params?: PMSimParams) => request<{ id: number }>('POST', '/api/pm/sim/accounts', { name, cash, params }),
  pmSimAccount: (id: number) => request<PMAccountView>('GET', `/api/pm/sim/accounts/${id}`),
  pmSimParams: (id: number, p: PMSimParams) => request<{ ok: boolean }>('PUT', `/api/pm/sim/accounts/${id}/params`, p),
  pmSimDelete: (id: number) => request<{ ok: boolean }>('DELETE', `/api/pm/sim/accounts/${id}`),
  pmSimOrder: (o: PMOrderReq) => request<PMOrder>('POST', '/api/pm/sim/orders', o),
  pmHalt: (on: boolean) => request<{ on: boolean }>('POST', '/api/pm/halt', { on }),
}
