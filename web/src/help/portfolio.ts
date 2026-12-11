// 组合与模拟盘（持仓与模拟盘、目标组合与定投、事件日历）的帮助条目与“这页怎么用”。键与 data-ux-block 一致，见 ./registry.ts。
import type { HelpEntry, PageHelpEntry } from './registry'

const SIM_SOURCE = '模拟盘撮合按实时行情成交，手续费、T+1 与一手规则按真实交易计算；所有委托先经模拟盘风控检查。'

export const PORTFOLIO_HELP: Record<string, HelpEntry> = {
  'sim-empty': {
    title: '还没有模拟盘',
    what: '没有模拟盘账户时的引导：建一个账户，设定初始资金与风控参数。',
    aim: 'risk',
    helps: '先用虚拟资金把想法跑一遍，验证自己能不能按计划买卖，再考虑真金白银。',
    source: '账户存在本地数据库，不连接任何真实券商。',
    track: '建账户后，收益与回撤在本页持续记录。',
    terms: ['simAccount'],
  },
  holdings: {
    title: '持仓',
    what: '模拟盘当前持有的股票：数量、成本、现价、盈亏和仓位占比，可用数量考虑了 T+1。',
    aim: 'sell',
    helps: '看清每只赚了多少、亏了多少、占比是不是过重，决定该止盈、止损还是继续拿。',
    source: SIM_SOURCE,
    track: '账户整体收益与回撤在本页上方。',
    terms: ['simAccount', 'tPlusOne', 'riskQuota'],
  },
  'order-feedback': {
    title: '委托结果',
    what: '下单或调仓后的结果提示：已提交、已成交，或被风控拒绝的原因。',
    aim: 'risk',
    helps: '被拒单时会写清楚是哪条风控限制（例如单只股票仓位上限），按提示调整即可。',
    source: SIM_SOURCE,
    track: '不涉及信号，没有战绩。',
    terms: ['riskQuota'],
  },
  'rebalance-panel': {
    title: '按建议调仓',
    what: '把首页的建议仓位换算成调仓清单：要买卖哪些、各多少股，逐条经风控预检。',
    aim: 'time',
    helps: '照着建议调仓时不用自己算；预检不通过的条目会标出来，确认无误再提交。',
    source: '模拟盘持仓、实时价格与首页仓位建议。',
    track: '仓位建议的战绩在信号战绩页。',
    trackPage: 'signals',
    terms: ['positionAdvice', 'riskQuota', 'boardLot'],
  },
  'confirm-rebalance': {
    title: '确认调仓',
    what: '调仓清单的确认按钮：只有全部条目都通过风控预检才能提交。',
    aim: 'risk',
    helps: '最后再看一眼数量和金额，确认后才真正下模拟单。',
    source: SIM_SOURCE,
    track: '不涉及信号，没有战绩。',
  },
  'holding-events': {
    title: '持仓事件',
    what: '你持仓股票近期与即将发生的事件：分红除权、解禁、财报、股东大会等。',
    aim: 'risk',
    helps: '提前知道限售解禁和财报日，避免被事件影响时才发现。',
    source: '事件日历，每天收盘后同步。',
    track: '不涉及信号，没有战绩。',
    trackPage: 'calendar',
  },
  'risk-quota': {
    title: '风控额度',
    what: '每项风控限制的已用和剩余：单只股票仓位、单个行业仓位、单日亏损、单日委托次数等。',
    aim: 'risk',
    helps: '额度快用完时就该停手；超过上限的委托会被直接拒绝，防止冲动交易。',
    source: '模拟盘风控参数与当前持仓、当日委托，实时计算。',
    track: '不涉及信号，没有战绩。',
    terms: ['riskQuota'],
  },
  'calendar-events': {
    title: '事件列表',
    what: '按日期排列的事件：分红、解禁、财报披露、股东大会、宏观数据发布等，可只看自选持仓。',
    aim: 'risk',
    helps: '把下周要发生的事提前排在日历上，重仓股有解禁或财报时提前做准备。',
    source: '免费公开事件数据，每天收盘后同步。',
    track: '不涉及信号，没有战绩。',
  },
}

export const PORTFOLIO_PAGES: Record<string, PageHelpEntry> = {
  sim: {
    title: '持仓与模拟盘',
    summary: '用虚拟资金按真实规则交易：看持仓与风控额度，照首页建议一键调仓。',
    steps: [
      '没有账户先新建一个，设定初始资金和风控参数。',
      '看持仓的盈亏和仓位占比，以及上方账户的整体收益与回撤。',
      '点“按建议调仓”生成调仓清单，确认预检全部通过后提交。',
      '留意风控额度和持仓事件，额度快满或有解禁、财报时谨慎操作。',
    ],
    blocks: ['holdings', 'risk-quota', 'rebalance-panel', 'holding-events', 'order-feedback'],
  },
  portfolio: {
    title: '目标组合与定投',
    summary: '按目标权重建一个组合，用本地历史数据分析它的收益、回撤、贡献、相关性与行业归因（基准沪深300）。',
    steps: [
      '点“新建组合”，填入股票或 ETF 与各自的目标权重。',
      '选择再平衡方式（不再平衡、按月、按季、按年）、月定投金额与交易成本。',
      '看组合相对沪深300 的收益与回撤，以及每个成分贡献了多少。',
      '行业 Brinson 归因告诉你超额收益来自“选对了行业”还是“行业里选对了股票”。',
    ],
    blocks: [],
  },
  calendar: {
    title: '事件日历',
    summary: '把分红、解禁、财报、宏观数据发布等事件按日期排好，提前为持仓做准备。',
    steps: [
      '默认按日期列出近期事件，可切换只看自选与持仓。',
      '重点看解禁和财报：大比例解禁前后股价常有波动。',
      '点股票名称直接去看盘页。',
    ],
    blocks: ['calendar-events'],
  },
}
