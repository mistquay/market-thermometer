// P9-B2：「插件与模块」页与新手引导共用的功能模块清单（单一事实来源）。
// 需能被 node --test 直接导入：只用可擦除的类型语法。

export type ModuleDef = {
  key: string
  label: string // 插件与模块页卡片标题
  guideLabel: string // 新手引导里的标题
  badge: string
  desc: string
  guideDesc: string
  kind: 'sidebar' | 'card' // sidebar：控制侧栏/子导航页面；card：控制首页卡片
  defaultOn: boolean
  pluginHint?: string
}

export const MODULE_DEFS: ModuleDef[] = [
  { key: 'backtest', label: '策略回测', guideLabel: '策略回测与验证', badge: '进阶投研', kind: 'sidebar', defaultOn: true,
    desc: '验证不同温度与估值参数在历史牛熊中的真实净值、回撤与胜率。', guideDesc: '对比温度计、分层持仓与买入持有的历史收益和回撤' },
  { key: 'portfolio', label: '组合与定投', guideLabel: '基金/ETF 组合与定投', badge: '进阶投研', kind: 'sidebar', defaultOn: true,
    desc: '创建多只股票/ETF/场外基金组合，模拟定期再平衡与月度定投回报，并查看事件日历。', guideDesc: '跟踪多资产组合净值、再平衡与每月定投回报' },
  { key: 'sim', label: '模拟交易', guideLabel: 'A 股模拟交易', badge: '进阶投研', kind: 'sidebar', defaultOn: true,
    desc: '用虚拟本金演练按温度计仓位调仓，记录每一笔模拟交割单。', guideDesc: '零成本体验按温度计信号调仓与委托记录' },
  { key: 'notes', label: '研究笔记', guideLabel: '投研复盘笔记', badge: '进阶投研', kind: 'sidebar', defaultOn: true,
    desc: '为个股、基金或市场大盘撰写 Markdown 复盘笔记。', guideDesc: '随手记录每次操作理由与复盘心得' },
  { key: 'crypto', label: '加密行情', guideLabel: '7×24 加密行情', badge: '全球扩展', kind: 'sidebar', defaultOn: false,
    desc: '7×24 小时跟踪 BTC / ETH 实时报价与本地多周期 K 线。', guideDesc: '比特币 / 以太坊实时价格与本地多周期 K 线（需安装币安/欧易插件）',
    pluginHint: '建议配合「币安 Binance」或「欧易 OKX」插件使用' },
  { key: 'predict', label: 'Polymarket 预测市场', guideLabel: 'Polymarket 预测市场', badge: '全球扩展', kind: 'sidebar', defaultOn: false,
    desc: '全球二元预测事件跟踪、盘口深度采集、套利监控与模拟盘。', guideDesc: '二元事件概率、盘口深度与套利监控（需安装 Polymarket 插件）',
    pluginHint: '建议配合「Polymarket」插件使用' },
  { key: 'tdxUnusual', label: '盘中异动卡片', guideLabel: '首页盘中异动卡片', badge: '首页卡片', kind: 'card', defaultOn: true,
    desc: '今日市场显示通达信盘中异动最近 20 条（交易时段每分钟刷新）。', guideDesc: '今日市场显示通达信盘中异动最近 20 条（交易时段每分钟刷新）' },
  { key: 'tdxTopBoard', label: '涨跌排行卡片', guideLabel: '首页涨跌排行卡片', badge: '首页卡片', kind: 'card', defaultOn: true,
    desc: '今日市场显示通达信涨幅/跌幅/振幅/换手/量比排行（各 10 条）。', guideDesc: '今日市场显示通达信涨幅/跌幅/振幅/换手/量比排行（各 10 条）' },
]

/** 前端默认模块开关（后端尚未返回时使用）。 */
export function defaultModules(): Record<string, boolean> {
  return Object.fromEntries(MODULE_DEFS.map((def) => [def.key, def.defaultOn]))
}

/** 把后端返回的模块开关与默认值合并：缺失的已知键取默认值，未知键原样保留。 */
export function withModuleDefaults(saved: Record<string, boolean> | null | undefined): Record<string, boolean> {
  return { ...defaultModules(), ...(saved ?? {}) }
}

/** 极简模式：关闭全部已知模块，保留清单之外（例如更新版本新增）的模块键不被抹除。 */
export function minimalModules(current: Record<string, boolean>): Record<string, boolean> {
  return { ...current, ...Object.fromEntries(MODULE_DEFS.map((def) => [def.key, false])) }
}
