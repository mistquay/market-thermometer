// 策略与战绩（信号战绩、策略回测）的帮助条目与“这页怎么用”。键与 data-ux-block 一致，见 ./registry.ts。
import type { HelpEntry, PageHelpEntry } from './registry'

const TRACK_SOURCE = '信号日志与日线行情，每个交易日收盘后更新；回测与上线后真实跟踪分开统计。'

export const STRATEGY_HELP: Record<string, HelpEntry> = {
  'conclusion-overview': {
    title: '战绩一句话',
    what: '信号战绩页最上面的一句话：现在哪些信号上线后跑赢了基线、哪些样本还不够。',
    aim: 'risk',
    helps: '先知道哪些提示值得信、哪些还在观察期，再去看具体的仓位建议或选股候选。',
    source: TRACK_SOURCE,
    track: '就在这页。',
    terms: ['baseline', 'sampleSize', 'liveTrack'],
  },
  'position-verdict': {
    title: '仓位建议靠不靠谱',
    what: '首页仓位建议这条规则的回测结论：年化跑赢还是跑输对照（例如买入持有）、差多少个百分点。',
    aim: 'risk',
    helps: '决定首页的仓位建议要不要照做之前，先看它过去的表现。跑输对照时会直接写“不建议照着加减仓”。',
    source: TRACK_SOURCE,
    track: '就在这页；回测细节在策略回测。',
    trackPage: 'backtest',
    terms: ['hitRate', 'excess', 'baseline', 'outSample'],
  },
  'track-overview': {
    title: '信号战绩总览',
    what: '全部信号（仓位建议、择时、价格告警、选股方案、资讯、盘中异动）的战绩表：回测成绩、上线后表现、样本数，可切换看几个交易日后的表现。',
    aim: 'risk',
    helps: '把所有“系统告诉你的话”放在一张表里比较，信得过的多参考，样本不足或跑输基线的少参考。',
    source: TRACK_SOURCE,
    track: '就在这页。',
    terms: ['hitRate', 'excess', 'sampleSize', 'liveTrack', 'signal'],
  },
  'timing-zero-reason': {
    title: '为什么没有择时信号',
    what: '择时信号为 0 时的说明：是条件一直没触发，还是数据不够。',
    aim: 'risk',
    helps: '没有信号也是一种结论；这里告诉你是“市场没到阈值”，还是“缺数据需要补”。',
    source: '择时规则与温度计历史，每日收盘后更新。',
    track: '择时信号的战绩在本页表格。',
    trackPage: 'signals',
  },
  'backtest-entry': {
    title: '回测入口',
    what: '去策略回测的入口：把温度计、自定义因子、ETF 轮动等策略放到历史里跑一遍。',
    aim: 'buy',
    helps: '想自己改规则（例如换阈值）之前，先在历史里验证，别直接拿真钱试。',
    source: '本地日线与估值库。',
    track: '回测结果在策略回测页；上线后表现在信号战绩。',
    trackPage: 'backtest',
  },
  'run-backtest': {
    title: '运行回测',
    what: '按当前参数在历史数据上跑一遍策略，得到收益、回撤、夏普和与基准、基线的对比。',
    aim: 'buy',
    helps: '用历史检验想法：收益看着高但回撤也大、或跑输简单基线的，都不值得用。',
    source: '本地日线与估值库，回测在本机计算。',
    track: '结果第一行是白话结论；样本外表现单独列出。',
    terms: ['cagr', 'maxDD', 'sharpe', 'benchmark', 'baseline', 'outSample'],
  },
  conclusion: {
    title: '回测结论',
    what: '回测结果的第一行白话结论：这套策略比基准和基线多赚还是少赚、最难受时亏多少。',
    aim: 'risk',
    helps: '不用读懂所有指标也能知道这套策略值不值得用；跑输对照时会用黄色直接说。',
    source: '由本次回测结果按固定规则生成。',
    track: '就是本次回测的结论；上线后表现在信号战绩。',
    trackPage: 'signals',
    terms: ['excess', 'maxDD', 'baseline'],
  },
  'rule-note': {
    title: '规则说明',
    what: '回测结果下的一行：首页仓位建议实际用的是“纯估值档”，这里补一句那条规则同期的回测表现。',
    aim: 'risk',
    helps: '确认你回测的就是首页在用的那条规则，避免拿 A 的回测去相信 B 的建议。',
    source: '与回测结果同时生成。',
    track: '各信号战绩在信号战绩页。',
    trackPage: 'signals',
  },
  'lab-empty': {
    title: '参数网格',
    what: '温度计实验室还没运行时的说明：参数网格会把阈值等参数的多种组合各跑一遍回测。',
    aim: 'risk',
    helps: '看当前参数在一堆候选里排第几，判断它是不是碰巧调出来的好成绩（过拟合）。',
    source: '本地日线与估值库，网格在本机计算，默认 64 组。',
    track: '按样本外成绩排序；保存的参数集需要确认后才生效。',
    terms: ['outSample', 'sharpe', 'maxDD'],
  },
}

export const STRATEGY_PAGES: Record<string, PageHelpEntry> = {
  signals: {
    title: '信号战绩',
    summary: '系统给出的每一种提示（仓位、择时、选股、资讯），过去和上线后到底准不准。',
    steps: [
      '先读最上面的一句话：哪些信号跑赢了基线、哪些样本不够。',
      '看“仓位建议靠不靠谱”，决定首页的建议仓位要不要照做。',
      '在总览表里按信号比较回测与上线后表现，样本不足的先观察。',
      '想改规则就去策略回测验证，别直接改了就用。',
    ],
    blocks: ['conclusion-overview', 'position-verdict', 'track-overview', 'backtest-entry'],
  },
  backtest: {
    title: '策略回测',
    summary: '把一套买卖规则放到历史里跑一遍，看收益、回撤，以及有没有跑赢基准和简单基线。',
    steps: [
      '选择策略类型（温度计、自定义因子、ETF 轮动、多因子）并调整参数。',
      '设置起始日期、样本外分割点、交易成本，点“运行回测”。',
      '先读第一行白话结论，再看净值曲线、回撤和交易明细。',
      '重点看样本外：样本外也好，才说明规则不是事后拟合出来的。',
    ],
    blocks: ['run-backtest', 'conclusion', 'rule-note'],
  },
}
