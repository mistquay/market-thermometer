// 选股页的帮助条目与“这页怎么用”。键与 data-ux-block 一致，见 ./registry.ts。
import type { HelpEntry, PageHelpEntry } from './registry'

export const SCREENER_HELP: Record<string, HelpEntry> = {
  preset: {
    title: '选股方案',
    what: '几套现成的筛选条件（例如低估值高股息、高 ROE 低负债），点一下就按这套条件筛出全市场的候选。每张卡片带回测与上线后的战绩。',
    aim: 'buy',
    helps: '不用自己从几十个指标里拼条件；先挑战绩靠谱的方案，再在候选里结合看盘判断。候选不等于买入建议。',
    source: '日线、估值与财报每日收盘后同步；方案在每个调仓日重算。回测近 3 年、每月换成前 10 只，上线后每天收盘记录前 10 只并跟踪。',
    track: '卡片上的战绩条；完整回测与上线后表现在信号战绩页。',
    trackPage: 'signals',
    terms: ['screenerPreset', 'peTTM', 'pb', 'roe', 'dividendYield', 'pct5y', 'excess', 'liveTrack'],
  },
  // v4 P11：一句话选股、自定义条件分组、条件回测与结果表。
  'nl-query': {
    title: '一句话选股',
    what: '用一句大白话说出想找的股票（例如“市值 100 亿以上、股息率 3% 以上、近 20 天没怎么跌的银行股”），系统先把它变成一组条件片给你确认，你点“按这些条件筛选”才会筛。',
    aim: 'time',
    helps: '不用在几十个输入框里找参数；“没怎么跌”“低估值”这类说法会写明按什么数字理解，不对就改或删。条件片就是要筛的全部条件，不会偷偷加别的。',
    source: '先用规则解析（市值、PE、PB、股息率、涨跌、ROE、负债率、净利润增速、估值分位、均线、行业等常见说法）；规则解析不了的片段，配置了 AI 模型（OpenAI 兼容接口）时才交给模型，模型给的条件标“AI”。没配模型时这些说法会提示“暂不支持，已忽略”。',
    track: '这里只生成条件、不给买卖建议，所以没有战绩；按条件选出来的结果看下方“这组条件过去 3 年回测”。',
    terms: ['peTTM', 'pb', 'dividendYield', 'roe', 'pct5y'],
  },
  'custom-conditions': {
    title: '自定义条件',
    what: '手动加减筛选条件，按估值、规模、走势、财务、行业五组排列；收起时显示已选了几个条件。',
    aim: 'buy',
    helps: '在方案或一句话的基础上微调：例如再加“行业内 PE 分位 ≤30%”只留行业里便宜的。也可以切到综合打分、回看历史某一天的截面。',
    source: '日线、估值、财报与分红均为本地数据，每日收盘后同步；财报与分红只覆盖市值前 300 与自选、持仓时，用到它们的条件只在这些股票里筛。',
    track: '条件本身没有战绩；这组条件的历史表现看结果表上方的“过去 3 年回测”，或带入多因子回测看完整净值。',
    trackPage: 'backtest',
    terms: ['peTTM', 'pb', 'pct5y', 'roe', 'dividendYield', 'totalMv', 'industry'],
  },
  'condition-backtest': {
    title: '这组条件过去 3 年回测',
    what: '把当前这组条件放回过去 3 年：每个月按当时的数据重新筛一遍，从候选里挑前 10 只等权持有，算出年化收益、相对沪深300 的超额和最大回撤。',
    aim: 'risk',
    helps: '先看这组条件过去靠不靠谱再用：超额为负或回撤很大的条件要慎用。候选太少的月份太多时不给年化，只说样本不够。',
    source: '多因子截面回测（与选股方案战绩同一口径）：只用当时及以前的数据，计佣金滑点与印花税，剔除 ST；行业、板块与自选只有当前名单，用到时含后视信息。后台排队，约 2 分钟出结果，同一组条件会复用结果。',
    track: '点“复算 →”在多因子回测页看净值曲线与每次调仓。',
    trackPage: 'backtest',
    terms: ['cagr', 'excess', 'maxDD', 'benchmark', 'rebalanceDay'],
  },
  'screener-results': {
    title: '选股结果',
    what: '按当前条件筛出的候选，每行是名称 + 代码与估值、行业、财务、涨跌等指标；点表头排序，点行业名只看该行业，点一行进看盘。',
    aim: 'buy',
    helps: '在候选里挑估值低（PE、PB 及 5 年分位低）、赚钱能力强（ROE 高）、分红多（股息率高）的，再到看盘页结合分时与资讯判断。候选不等于买入建议。',
    source: '本地全市场日线、估值（市值、PE、PB）与财报分红；表头写着截面日期与全市场样本数。',
    track: '结果本身没有战绩；内置方案的战绩在方案卡片上，自定义条件看上方的“过去 3 年回测”。',
    trackPage: 'signals',
    terms: ['peTTM', 'pb', 'pct5y', 'roe', 'dividendYield', 'totalMv'],
  },
}

export const SCREENER_PAGES: Record<string, PageHelpEntry> = {
  screener: {
    title: '选股',
    summary: '从全市场找候选：先用现成方案，再按需要加减条件，候选可以一键加自选或去看盘。',
    steps: [
      '在顶部“一句话选股”里说出想找什么，确认条件片后点“按这些条件筛选”；或在“选股方案”里点一张卡片，先看它的战绩是否靠谱。',
      '在结果表里按估值、ROE、股息率等排序，行业内比较用“行内分位”更公平。',
      '需要时展开“自定义条件”（按估值、规模、走势、财务、行业分组）缩小范围，并看结果表上方“这组条件过去 3 年回测”。',
      '把感兴趣的候选加入自选，到看盘页结合分时、资讯再判断。',
    ],
    blocks: ['nl-query', 'preset', 'custom-conditions', 'condition-backtest', 'screener-results'],
  },
}
