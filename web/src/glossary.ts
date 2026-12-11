// 回测与战绩页面的术语白话解释（方案第 4 节：专业术语第一次出现时给一句白话解释）。
// 用法：<Term k="sharpe">夏普</Term>，悬停或长按看解释；纯数据，可在 Node 里测试。

export const GLOSSARY = {
  totalRet: '整段时间一共赚了（或亏了）多少。',
  cagr: '把总收益摊到每一年，相当于每年稳定赚多少。不同长度的回测比较时看它。',
  maxDD: '从最高点跌到之后最低点的最大跌幅：拿着它最难受的时候会亏多少。',
  sharpe: '夏普比率：每承担一份波动换来多少超额收益。越高越好，1 以上算不错。',
  sortino: '下跌风险比（Sortino 比率）：和夏普类似，但只把下跌当风险（上涨的波动不算坏事）。越高越好。',
  calmar: '收益回撤比（Calmar 比率）：年化收益 ÷ 最大回撤。赚的钱够不够补偿最难受时的亏损，越高越好。',
  infoRatio: '超额稳定度（信息比率）：相对基准多赚的部分稳不稳定。超额收益 ÷ 超额收益的波动，越高越好。',
  turnover: '累计换手：一共买卖了多少倍本金。越高，手续费和冲击成本越多。',
  exposure: '平均仓位：平均有多少比例的钱在股票里，其余是现金。',
  switches: '调仓次数：仓位变动了多少次。',
  excess: '超额：比对照（基准或基线）多赚的部分，负数就是少赚。',
  hitRate: '命中率：看多之后涨了、看空之后跌了，算命中。50% 相当于抛硬币。',
  winRate: '胜率：赚钱的交易占全部交易的比例。',
  profitFactor: '盈亏比：赚钱交易的总盈利 ÷ 亏钱交易的总亏损。大于 1 才是整体赚钱。',
  vol: '年化波动：净值每年大概上下晃动多少，越大越颠簸。',
  outSample: '样本外：参数定下来之后才发生的那段行情。只有样本外也好，才说明不是“事后诸葛亮”。',
  baseline: '基线：一个简单到不用动脑的办法（例如只看估值、买入持有）。复杂规则跑不赢它，就不值得用。',
} as const

export type GlossaryKey = keyof typeof GLOSSARY

export function glossary(k: GlossaryKey): string {
  return GLOSSARY[k]
}

/** 页面上常见的指标标签 → 术语键，用于给已有的 KPI 标签补解释。 */
export const LABEL_TERMS: Record<string, GlossaryKey> = {
  累计收益: 'totalRet', 总收益: 'totalRet', 年化收益: 'cagr', 最大回撤: 'maxDD', 夏普: 'sharpe', 夏普比率: 'sharpe',
  信息比率: 'infoRatio', 超额稳定度: 'infoRatio', 下跌风险比: 'sortino', 收益回撤比: 'calmar', 年化超额: 'excess', 年化波动: 'vol', 交易胜率: 'winRate', 年化单边换手: 'turnover',
}
