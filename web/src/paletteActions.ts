// v4 P13：⌘K 命令面板的注册表与排序（方案 6.3）。五组：证券、动作、页面、设置项、问 AI。
// 纯数据 + 纯函数：需能被 node --test 直接导入（只用可擦除的类型语法，不 import 任何 TSX 或 api）。
// 这里只描述“选中后做什么”（PaletteEffect），真正执行（跳转、二次确认、写接口）在 CommandPalette 里。
import type { AIConfigState } from './aiChat.ts'
import { pageHref, pageMeta } from './navigationModel.ts'
import { SETTING_ITEMS, settingHref, type SettingItem } from './settings/settingsIndex.ts'
import { SETTINGS_TAB_LABEL } from './settingsTab.ts'

export type PaletteSection = '最近访问' | '证券' | '动作' | '页面' | '设置项' | '问 AI'

/** 有查询时的默认组顺序（同分时按这个顺序）；“问 AI”永远最后，除非输入以“问 AI”开头。 */
export const SECTION_ORDER: readonly PaletteSection[] = ['证券', '动作', '页面', '设置项', '问 AI']

/** 动作的作用对象：当前页面上的证券，或搜索命中的第一只证券。 */
export type PaletteTarget = { kind: string; code: string; name: string }

export type PaletteEffect =
  | { type: 'href'; href: string }
  /** 写操作：加自选（执行前必须二次确认）。 */
  | { type: 'watch-add'; target: PaletteTarget }
  /** 打开告警表单（预填对象）；保存仍由用户在表单里点。 */
  | { type: 'alert'; target?: PaletteTarget }
  /** 打开 AI 抽屉（带当前页面上下文）；question 为空时只打开不发送。 */
  | { type: 'ask-ai'; question: string }
  /** App 提供的快捷指令（同步、简报、主题等）。 */
  | { type: 'command'; key: string }

export type PaletteEntry = {
  key: string
  section: PaletteSection
  title: string
  detail: string
  effect: PaletteEffect
  /** 越小越靠前（0 标题以查询开头，1 标题包含，2 搜索词包含，3 部分词命中）。 */
  score: number
}

export const normalizeQuery = (value: string) => value.normalize('NFKC').trim().toLowerCase().replace(/\s+/g, ' ')

// “回测这只”“这个为什么跌”里的指代词：匹配页面、设置时去掉，只看剩下的关键词。
const DEICTIC = /这只|这支|这个|当前|该股|本股|它/g

/**
 * 文本匹配打分：标题以查询开头 0，标题包含 1，搜索词包含 2，按空格拆词全部命中或去掉指代词后命中 3；不命中返回 null。
 */
export function matchScore(query: string, title: string, keywords = ''): number | null {
  const q = normalizeQuery(query)
  if (!q) return 3
  const t = normalizeQuery(title)
  const k = normalizeQuery(keywords)
  if (t.startsWith(q)) return 0
  if (t.includes(q)) return 1
  if (k.includes(q)) return 2
  const words = q.split(' ').filter(Boolean)
  if (words.length > 1 && words.every((w) => t.includes(w) || k.includes(w))) return 3
  const core = q.replace(DEICTIC, '').replace(/\s+/g, ' ').trim()
  if (core && core !== q && core.length >= 2) {
    const coreWords = core.split(' ')
    if (coreWords.every((w) => t.includes(w) || k.includes(w))) return 3
  }
  return null
}

// ---- 问 AI ----

const ASK_PREFIX = /^(?:问\s*ai|ask\s*ai)[\s:：,，]*/i

/** 输入是不是“问 AI …”（这时问 AI 这一组排在最前，问题里去掉这个前缀）。 */
export function askAIQuestion(query: string): { explicit: boolean; question: string } {
  const raw = query.normalize('NFKC').trim()
  const m = raw.match(ASK_PREFIX)
  if (m) return { explicit: true, question: raw.slice(m[0].length).trim() }
  return { explicit: false, question: raw }
}

export const AI_SETTINGS_ITEM_HREF = '#/system/settings?tab=ai&item=ai.provider'

/** “问 AI”这一组：永远有一项；没配置模型时变成“配置 AI”。 */
export function askAIEntry(query: string, config: AIConfigState): PaletteEntry {
  const { question } = askAIQuestion(query)
  if (config === 'no') {
    return { key: 'ai:configure', section: '问 AI', title: '配置 AI 模型后才能问 AI', detail: '还没配置 · 去设置', effect: { type: 'href', href: AI_SETTINGS_ITEM_HREF }, score: 3 }
  }
  const title = question ? `问 AI：${question}` : '问 AI（带上当前页面）'
  return { key: 'ai:ask', section: '问 AI', title, detail: '打开 AI 副驾', effect: { type: 'ask-ai', question }, score: 3 }
}

// ---- 动作 ----

// 深链约定：“回测这只” #/strategy/backtest?workbench=custom&target=<stock|fund>:<代码>（backtestRoute.ts 解析）；
// “在云图定位” #/cloud?code=<代码>（v4 P6 云图页加载与 hash 变化时定位；不在当前范围时先切到 A股全图）。

export type ActionEnv = {
  /** 已启用（导航可达）的页面键。 */
  pages: ReadonlySet<string>
}

type ActionDef = {
  key: string
  /** 有对象时的标题前缀（后面接“：代码 名称”）。 */
  title: string
  /** 没有对象时的标题与去向。 */
  fallback?: { title: string; effect: (env: ActionEnv) => PaletteEffect }
  keywords: string
  /** 适用的证券类别；不写表示不需要对象。 */
  kinds?: readonly string[]
  detail: string
  available: (env: ActionEnv) => boolean
  effect: (target: PaletteTarget | undefined, env: ActionEnv) => PaletteEffect
}

const has = (env: ActionEnv, page: string) => env.pages.has(page) && pageMeta(page) !== undefined

/**
 * 动作注册表。写操作（加自选）执行前二次确认；“按建议调仓”只打开模拟盘的调仓预览，下单仍在模拟盘页面、经核心风控检查。
 */
export const ACTION_DEFS: readonly ActionDef[] = [
  {
    key: 'watch-add', title: '加入自选', keywords: '加自选 加入自选 自选 关注 收藏 watchlist add', kinds: ['stock', 'fund'], detail: '需确认',
    fallback: { title: '加入自选（先打开一只股票，或输入代码）', effect: () => ({ type: 'href', href: pageHref('quote') }) },
    available: (env) => has(env, 'quote'),
    effect: (t) => (t ? { type: 'watch-add', target: t } : { type: 'href', href: pageHref('quote') }),
  },
  {
    key: 'alert', title: '设价格告警', keywords: '设告警 价格告警 告警 提醒 盯盘 报警 alert', kinds: ['stock', 'fund', 'crypto'], detail: '打开告警表单',
    fallback: { title: '新建盯盘告警', effect: () => ({ type: 'alert' }) },
    available: () => true,
    effect: (t) => ({ type: 'alert', target: t }),
  },
  {
    key: 'backtest', title: '回测这只', keywords: '回测这只 回测 策略回测 backtest 买卖点 自定义策略', kinds: ['stock', 'fund'], detail: '自定义策略回测',
    fallback: { title: '回测这只（先打开一只股票）', effect: () => ({ type: 'href', href: pageHref('backtest', { workbench: 'custom' }) }) },
    available: (env) => has(env, 'backtest'),
    effect: (t) => ({ type: 'href', href: t ? pageHref('backtest', { workbench: 'custom', target: `${t.kind}:${t.code}` }) : pageHref('backtest', { workbench: 'custom' }) }),
  },
  {
    key: 'cloud', title: '在云图里定位', keywords: '云图 定位 大盘云图 热力 行业 cloud locate', kinds: ['stock'], detail: '大盘云图',
    fallback: { title: '打开大盘云图', effect: () => ({ type: 'href', href: pageHref('cloud') }) },
    available: (env) => has(env, 'cloud'),
    effect: (t) => ({ type: 'href', href: t ? pageHref('cloud', { code: t.code }) : pageHref('cloud') }),
  },
  {
    key: 'rebalance', title: '按建议调仓（模拟盘预览）', keywords: '按建议调仓 调仓 建议仓位 模拟盘 调模拟盘 rebalance', detail: '先预览，确认后才下单',
    available: (env) => has(env, 'sim'),
    effect: () => ({ type: 'href', href: pageHref('sim', { action: 'rebalance' }) }),
  },
]

function targetLabel(t: PaletteTarget): string {
  return `${t.code} ${t.name}`.trim()
}

/**
 * 动作项。target 是当前页面上的证券（或搜索命中的证券）；没有对象或类别不适用时用兜底标题。
 * forTarget=true 表示对象来自搜索命中（不要求查询命中动作关键词，只列适用的动作）。
 */
export function actionEntries(query: string, env: ActionEnv, target?: PaletteTarget, forTarget = false): PaletteEntry[] {
  const out: PaletteEntry[] = []
  for (const def of ACTION_DEFS) {
    if (!def.available(env)) continue
    const applies = target !== undefined && def.kinds !== undefined && def.kinds.includes(target.kind)
    if (forTarget && !applies) continue
    const title = applies ? `${def.title}：${targetLabel(target)}` : def.kinds ? def.fallback?.title ?? def.title : def.title
    const score = forTarget ? 2 : matchScore(query, applies ? def.title : title, def.keywords)
    if (score === null) continue
    const effect = applies ? def.effect(target, env) : def.kinds && def.fallback ? def.fallback.effect(env) : def.effect(undefined, env)
    out.push({ key: `action:${def.key}${applies ? `:${target.kind}:${target.code}` : ''}`, section: '动作', title, detail: def.detail, effect, score })
  }
  return out
}

// ---- 设置项 ----

/**
 * 设置项直接用 v4 P7 的设置项注册表（settings/settingsIndex.ts）：与设置页每一行的 data-setting-key 同一套键，
 * 跳转链接 #/system/settings?tab=<分组>&item=<键> 打开分组并滚到那一行高亮。这里只按命令面板的 matchScore 排序。
 */
export type PaletteSetting = SettingItem

/** 设置项的跳转链接（默认分组“通知”不写 ?tab=）。 */
export function settingEntryHref(item: Pick<SettingItem, 'key'>): string {
  return settingHref(item.key)
}

export function settingEntries(query: string, items: readonly SettingItem[] = SETTING_ITEMS, limit = 6): PaletteEntry[] {
  if (!normalizeQuery(query)) return []
  const out: PaletteEntry[] = []
  items.forEach((item) => {
    const score = matchScore(query, item.title, `${item.keywords ?? ''} ${item.desc} ${SETTINGS_TAB_LABEL[item.group]} 设置`)
    if (score === null) return
    out.push({ key: `setting:${item.key}`, section: '设置项', title: item.title, detail: `${SETTINGS_TAB_LABEL[item.group]} · ${item.desc}`, effect: { type: 'href', href: settingEntryHref(item) }, score })
  })
  return out.sort((a, b) => a.score - b.score).slice(0, limit)
}

// ---- 分组排序 ----

/**
 * 把各组条目排成最终列表：组内按分数；组之间按“组里最好的分数”，同分按 SECTION_ORDER；
 * “问 AI”永远最后一项，输入以“问 AI”开头时放最前。
 */
export function arrangePalette(groups: Partial<Record<PaletteSection, PaletteEntry[]>>, query: string): PaletteEntry[] {
  const { explicit } = askAIQuestion(query)
  const ask = groups['问 AI'] ?? []
  const ranked = SECTION_ORDER.filter((s) => s !== '问 AI')
    .map((section, order) => {
      const items = [...(groups[section] ?? [])].sort((a, b) => a.score - b.score)
      return { items, best: items.length ? items[0].score : Infinity, order }
    })
    .filter((g) => g.items.length > 0)
    .sort((a, b) => a.best - b.best || a.order - b.order)
    .flatMap((g) => g.items)
  return explicit ? [...ask, ...ranked] : [...ranked, ...ask]
}
