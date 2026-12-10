// WP-20：AI 策略一键闭环（生成草稿 → 预览回测 → AI 过拟合挑刺）的前端纯逻辑，可被 node --test 直接导入。
import { compactMetrics, documentText } from './aiWorkflow'
import { signedPct } from './fmt'
import { strategyReport } from './researchReports'
import type { CustomBacktestResult, CustomSpec, StrategyDraft } from './api'

/**
 * 点一次按钮预计消耗的 AI 调用次数：只有「挑刺评审」走模型（一次对话、不开放工具，计 1 次每日配额）；
 * 回测预览是本地计算，不消耗配额。草稿在点按钮之前已经生成，不重复计算。
 */
export const LOOP_AI_CALLS = 1

export const LOOP_REVIEW_PATH = '/api/ai/review/backtest'
export const LOOP_REVIEW_PROMPT = '请对这份 AI 策略草稿的回测预览做一次「过拟合挑刺」评审。'

export type LoopStepKey = 'draft' | 'backtest' | 'review'
export type LoopStepStatus = 'done' | 'running' | 'error' | 'pending'
export type LoopStep = { key: LoopStepKey; label: string; status: LoopStepStatus }

/**
 * 把草稿的规则合并进当前编辑器的设置（标的、区间、成本、仓位节奏等），得到可回测的完整 spec。
 * 与「载入规则编辑器」的合并口径一致：草稿只覆盖买卖规则与止损止盈，并清除外部插件（否则回测会跑插件而忽略草稿）。
 * execLag 缺省按「下一交易日收盘成交」（1），避免缺字段时后端按 0 处理带来前视偏差。
 */
export function previewSpec(base: CustomSpec, draft: StrategyDraft): CustomSpec {
  const spec: CustomSpec = {
    ...base,
    target: { ...base.target },
    buyLogic: draft.buyLogic,
    buyRules: draft.buyRules.map((rule) => ({ ...rule })),
    sellLogic: draft.sellLogic,
    sellRules: draft.sellRules.map((rule) => ({ ...rule })),
    stopLossPct: draft.stopLossPct,
    takeProfitPct: draft.takeProfitPct,
    trailingPct: draft.trailingPct,
    execLag: base.execLag ?? 1,
  }
  delete spec.plugin
  delete spec.pluginSettings
  return spec
}

/** 标的的人读名称，例如「沪深300 (000300)」。 */
export function targetLabel(spec: Pick<CustomSpec, 'target'>): string {
  const { name, code } = spec.target
  return name && name !== code ? `${name} (${code})` : code
}

/** 点击前的确认文案：说明要做哪几步、用什么设置，以及预计的 AI 调用次数。 */
export function loopConfirmMessage(spec: CustomSpec, aiCalls = LOOP_AI_CALLS): string {
  const range = spec.to ? `${spec.from} 至 ${spec.to}` : `${spec.from} 至今`
  return [
    `① 预览回测：用当前编辑器的设置回测这份草稿（${targetLabel(spec)}，${range}，样本外起始 ${spec.split || '未设'}，${spec.execLag === 0 ? '信号日' : '下一交易日'}收盘成交）。本地计算，不消耗 AI 配额。`,
    `② AI 挑刺：把回测摘要交给已配置的模型做过拟合评审。`,
    '',
    `预计 AI 调用 ${aiCalls} 次，计入每日 AI 对话配额；评审失败后重试会再计 1 次。`,
    '只读操作：不会保存策略，也不会下单。',
  ].join('\n')
}

/** 回测报告的标题与副标题。 */
export function loopReportTitle(result: Pick<CustomBacktestResult, 'spec'>): { title: string; name: string } {
  return { title: 'AI 策略草稿回测预览', name: targetLabel(result.spec) }
}

/** 挑刺评审的请求体，口径与回测页「AI 挑刺评审」按钮一致（kind=custom）。 */
export function loopReviewBody(result: CustomBacktestResult): Record<string, unknown> {
  const { title, name } = loopReportTitle(result)
  return {
    kind: 'custom',
    summary: documentText(strategyReport(title, name, result)),
    metrics: compactMetrics({ summary: result.summary, inSample: result.inSample, outSample: result.outSample }) ?? undefined,
    warnings: [],
  }
}

/** 三步的状态：草稿已生成；回测与评审按进度给出。 */
export function loopSteps(state: { backtest: 'running' | 'error' | 'done'; review: 'pending' | 'running' | 'error' | 'done' }): LoopStep[] {
  return [
    { key: 'draft', label: '生成草稿', status: 'done' },
    { key: 'backtest', label: '预览回测', status: state.backtest },
    { key: 'review', label: 'AI 挑刺', status: state.backtest === 'done' ? state.review : 'pending' },
  ]
}

/** 笔记归属：个股 / ETF 绑定到标的，指数与加密记为通用笔记。 */
export function loopNoteTarget(spec: Pick<CustomSpec, 'target'>): string {
  const { kind, code } = spec.target
  if ((kind === 'stock' || kind === 'fund') && /^\d{6}$/.test(code)) return `${kind}:${code}`
  return 'general'
}

/** 存成研究笔记的标题。 */
export function loopNoteTitle(result: Pick<CustomBacktestResult, 'spec' | 'summary'>): string {
  return `AI 策略闭环 · ${targetLabel(result.spec)} · ${result.summary.to}`
}

const metricRow = (label: string, m: CustomBacktestResult['summary'] | undefined) =>
  m ? `| ${label} | ${m.from} ~ ${m.to} | ${signedPct(m.totalRet, 2)} | ${signedPct(m.cagr, 2)} | ${signedPct(m.maxDD, 2)} | ${Number.isFinite(m.sharpe) ? m.sharpe.toFixed(2) : '—'} | ${m.trades} | ${signedPct(m.benchRet, 2)} |` : ''

/** 研究笔记正文：草稿规则 + 回测摘要 + AI 挑刺结论（Markdown）。 */
export function loopNoteMarkdown({ text, draft, rules, result, review }: {
  /** 用户输入的自然语言描述。 */
  text?: string
  draft: StrategyDraft
  /** 规则的人读描述（可选），例如「买入 MA20 上穿 MA60」。 */
  rules?: string[]
  result: CustomBacktestResult
  review: string
}): string {
  const lines: string[] = ['## 策略草稿']
  if (text?.trim()) lines.push(`> ${text.trim().replace(/\s*\n\s*/g, ' ')}`, '')
  for (const rule of rules ?? []) if (rule) lines.push(`- ${rule}`)
  lines.push('', '```json', JSON.stringify(draft, null, 2), '```', '')
  lines.push('## 回测预览', `${targetLabel(result.spec)} · ${result.from} ~ ${result.to}（${result.days} 个交易日） · ${result.spec.execLag === 0 ? '信号日' : '下一交易日'}收盘成交 · 单边成本 ${result.spec.costBps} bp`, '')
  lines.push('| 样本 | 区间 | 累计收益 | 年化收益 | 最大回撤 | 夏普 | 交易次数 | 基准收益 |', '|---|---|---|---|---|---|---|---|')
  for (const row of [metricRow('全区间', result.summary), metricRow('样本内', result.inSample), metricRow('样本外', result.outSample)]) if (row) lines.push(row)
  lines.push('', '## AI 过拟合挑刺', review.trim() || '（无内容）', '', '---', '以上由本地只读数据与 AI 生成，仅供研究参考，不构成投资建议。')
  return lines.join('\n')
}
