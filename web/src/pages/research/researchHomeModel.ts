// V16：研究区首页（#/research）的卡片清单，纯数据与纯函数，供 node --test 直接导入（只用可擦除的类型语法）。
// 卡片顺序、名称与模块开关都从 navigationModel 推导；这里只补“帮你做什么”的白话说明。
import { disabledModuleOf, pageHref, pageMeta, visibleSubpages, WORKSPACES } from '../../navigationModel.ts'
import { MODULE_DEFS } from '../../moduleCatalog.ts'

/** 方案第 4 节“四问”：每个研究工具帮用户做成哪一件事。 */
export type ResearchBenefit = 'buy' | 'sell' | 'risk' | 'time' | 'trust'

export const BENEFIT_LABEL: Record<ResearchBenefit, string> = {
  buy: '买得更好',
  sell: '卖得更好',
  risk: '少亏钱',
  time: '省时间',
  trust: '判断该不该信',
}

export type ResearchToolDef = {
  /** 页面键（navigationModel 的 PageMeta.path）。 */
  path: string
  benefit: ResearchBenefit
  /** 一句白话：这个工具回答什么问题。 */
  desc: string
  /** 页面里第一次出现的专业术语，配一句白话解释（悬停或小字显示）。 */
  term?: { name: string; plain: string }
}

export type ResearchGroupDef = {
  key: string
  title: string
  /** 分组第一行的一句话结论（方案第 4 节“结论先行”）。 */
  lead: string
  tools: ResearchToolDef[]
}

export const RESEARCH_GROUPS: ResearchGroupDef[] = [
  {
    key: 'valuation',
    title: '估值与周期',
    lead: '先看贵不贵：估值越便宜，长期回报越有底。',
    tools: [
      { path: 'valuation', benefit: 'buy', desc: '首页仓位建议的依据：宽基估值比价、市场广度、温度计四维与走势、行业 ETF 温度榜、算法推导和盘后简报。',
        term: { name: '股债利差', plain: '股票盈利收益率（1/市盈率）减去十年期国债收益率：越高说明股票相对债券越便宜。' } },
      { path: 'history', benefit: 'risk', desc: '沪深300、市场温度与估值三图联动的历史走势，看现在处在周期的哪个位置。',
        term: { name: '估值分位', plain: '当前估值在过去若干年里排第几：10% 表示只有 10% 的时间比现在更便宜。' } },
    ],
  },
  {
    key: 'model',
    title: '模型与验证',
    lead: '再看靠不靠谱：参数、因子和组合都先用历史数据验一遍。',
    tools: [
      { path: 'temperature-lab', benefit: 'trust', desc: '批量试温度计参数，看换一组参数后仓位建议的历史表现会变好还是变差。',
        term: { name: '样本外', plain: '只用当时以前的数据定参数，再用之后没见过的数据检验，防止“事后诸葛亮”。' } },
      { path: 'factors', benefit: 'buy', desc: '估值、动量、质量等选股因子过去能不能挑出跑赢的股票，按月统计。',
        term: { name: 'Rank IC', plain: '因子排名和下个月涨幅排名的相关程度：越大说明因子越管用，一般 0.03 以上才算有点用。' } },
      { path: 'combo', benefit: 'risk', desc: '把几条策略按权重拼成一个母组合回测，看分散以后回撤能不能变小。' },
    ],
  },
  {
    key: 'tools',
    title: 'AI 与笔记',
    lead: '把结论记下来，或者直接问本地数据。',
    tools: [
      { path: 'ai', benefit: 'time', desc: '用大白话问本地的估值、回测和选股数据；只读，不会替你下单。' },
      { path: 'notes', benefit: 'time', desc: '汇总在个股、基金、组合等处写下的复盘笔记，支持全文检索，一键回到对应标的。' },
    ],
  },
  {
    key: 'global',
    title: '全球市场',
    lead: '和 A 股主线无关，默认关闭；需要时一键启用，随时可在系统设置里关掉。',
    tools: [
      { path: 'crypto', benefit: 'time', desc: 'BTC、ETH 等加密货币 7×24 小时行情与本地多周期 K 线。' },
      { path: 'predict', benefit: 'time', desc: 'Polymarket 全球二元预测事件的概率、盘口深度与套利监控。' },
    ],
  },
]

export type ResearchCard = ResearchToolDef & {
  label: string
  href: string
  /** 所属模块已关闭时为模块键（卡片显示“未启用 → 启用”）；否则为 null。 */
  disabledModule: string | null
  /** 模块关闭时的启用按钮文案，以及需要配合的插件提示。 */
  enableLabel?: string
  pluginHint?: string
}

export type ResearchGroup = Omit<ResearchGroupDef, 'tools'> & { cards: ResearchCard[] }

/** 研究首页的分组卡片：已关闭模块的工具不隐藏，而是显示启用入口（研究首页就是这些二级功能的总入口）。 */
export function researchGroups(modules: Record<string, boolean>): ResearchGroup[] {
  return RESEARCH_GROUPS.map((group) => ({
    key: group.key,
    title: group.title,
    lead: group.lead,
    cards: group.tools.map((tool) => {
      const meta = pageMeta(tool.path)
      const disabledModule = disabledModuleOf(tool.path, modules)
      const def = disabledModule ? MODULE_DEFS.find((item) => item.key === disabledModule) : undefined
      return {
        ...tool,
        label: meta?.label ?? tool.path,
        href: pageHref(tool.path),
        disabledModule,
        enableLabel: def ? `启用${def.label}` : undefined,
        pluginHint: def?.pluginHint,
      }
    }),
  }))
}

/** 研究区的全部工具页（不含首页自己）：研究首页必须逐个列出，供测试核对不漏项。 */
export function researchToolPaths(): string[] {
  return (WORKSPACES.find((workspace) => workspace.key === 'research')?.pages ?? []).filter((path) => path !== 'research')
}

/** 首页一句话结论：启用了几个研究工具，几个关闭（关闭的写名字，提示可以一键启用）。 */
export function researchSummary(modules: Record<string, boolean>): string {
  const all = researchToolPaths()
  const enabled = visibleSubpages('research', modules).filter((page) => page.path !== 'research').length
  const off = all.filter((path) => disabledModuleOf(path, modules) !== null).map((path) => pageMeta(path)?.label ?? path)
  if (!off.length) return `${all.length} 个研究工具全部可用。`
  return `${enabled} 个研究工具可用；${off.join('、')}未启用，可在下方一键启用。`
}
