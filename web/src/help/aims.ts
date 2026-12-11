// 四问检验（v3 原则 1）的显示名：这块帮你买得更好、卖得更好、少亏钱，还是省时间。
// 单独成文件，ui/HelpTip 只引这几个字，不把整份帮助注册表拉进面板所在的分块。
export type HelpAim = 'buy' | 'sell' | 'risk' | 'time'

export const AIM_LABEL: Record<HelpAim, string> = { buy: '买得更好', sell: '卖得更好', risk: '少亏钱', time: '省时间' }
