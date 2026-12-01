// 温度、估值档与择时信号状态的通俗化展示规则。

import type { Num, ValuationMode } from './api'

export const VALUATION_ANCHORS: Record<ValuationMode, string> = {
  erp: '股债利差（ERP）分位反向',
  pe: 'PE(TTM) 分位',
  blend: 'ERP 反向分位与 PE 分位各半',
  neutral: '仅按择时温度',
}

export function valuationWindowLabel(samples: number) {
  if (samples === 2520) return '约 10 年'
  if (samples === 1260) return '约 5 年'
  if (samples === 756) return '约 3 年'
  return `${samples} 个交易日`
}

export type Zone = { key: string; label: string; color: string; advice: string }

const Z = {
  extremeCold: {
    key: 'extreme-cold',
    label: '极寒冰点',
    color: 'var(--t-cold-2)',
    advice: '市场情绪处于历史极度低迷区，往往对应中长期底部布局窗口，切忌恐慌割肉。',
  },
  cold: {
    key: 'cold',
    label: '偏冷低迷',
    color: 'var(--t-cold-1)',
    advice: '交投清淡、情绪偏冷，适合按计划分批定投或耐心持有底仓。',
  },
  neutral: {
    key: 'neutral',
    label: '温和正常',
    color: 'var(--t-neutral)',
    advice: '市场冷热适中，维持估值对应的常规仓位即可，多看少动。',
  },
  hot: {
    key: 'hot',
    label: '情绪升温',
    color: 'var(--t-hot-1)',
    advice: '市场赚钱效应活跃，持有为主，不建议盲目追高加仓。',
  },
  extremeHot: {
    key: 'extreme-hot',
    label: '极度过热',
    color: 'var(--t-hot-2)',
    advice: '成交与情绪高度亢奋，注意防范冲高回落风险，若估值昂贵可分批兑现利润。',
  },
} satisfies Record<string, Zone>

/** ≤20 极寒冰点｜(20,35] 偏冷低迷｜(35,70) 温和正常｜[70,80) 情绪升温｜≥80 极度过热 */
export function zoneOf(x: Num): Zone | null {
  if (x === null) return null
  if (x <= 20) return Z.extremeCold
  if (x <= 35) return Z.cold
  if (x < 70) return Z.neutral
  if (x < 80) return Z.hot
  return Z.extremeHot
}

export const TIER_TEXT: Record<string, string> = {
  cheap: '低估便宜',
  fair: '估值合理',
  expensive: '高估偏贵',
}

export const TIER_SHORT: Record<string, string> = {
  cheap: '便宜',
  fair: '合理',
  expensive: '昂贵',
}

export const TIER_COLOR: Record<string, string> = {
  cheap: 'var(--t-cold-2)',
  fair: 'var(--t-neutral)',
  expensive: 'var(--t-hot-2)',
}

export function fmt(x: Num, digits = 1, suffix = '') {
  return x === null ? '—' : `${x.toFixed(digits)}${suffix}`
}

export const EVENT_TEXT: Record<string, string> = {
  ARMED_BOTTOM: '进入底部观察区',
  ARMED_TOP: '进入顶部警戒区',
  BUY_DIP: '底部买入信号',
  SELL_PEAK: '顶部减仓信号',
  DISARMED: '解除观察 / 警戒',
  VALUATION_TIER_CHANGE: '估值档位切换',
  DATA_DEGRADED: '个别数据缺数',
}

export const PHASE_TEXT: Record<string, string> = {
  IDLE: '平稳观望',
  BOTTOM_ARMED: '底部观察区',
  TOP_ARMED: '顶部警戒区',
  BOTTOM_COOLDOWN: '底部信号静默期',
  TOP_COOLDOWN: '顶部信号静默期',
}

export const PHASE_HINT: Record<string, string> = {
  IDLE: '当前未触发极端择时条件，建议按估值档位保持常规底仓，无需频繁操作。',
  BOTTOM_ARMED: '市场已跌入冰点观察区！正在等待情绪止跌回暖确认（右侧企稳后再发买入信号，避免过早接飞刀）。',
  TOP_ARMED: '市场已进入过热警戒区！正在观察亢奋情绪是否见顶回落（一旦拐头将发出减仓信号）。',
  BOTTOM_COOLDOWN: '近期刚刚触发过底部买入信号，当前处于信号静默保护期，避免同一波底部重复加仓。',
  TOP_COOLDOWN: '近期刚刚触发过顶部减仓信号，当前处于信号静默保护期，耐心等待情绪自然消化。',
}

/** 将后端历史事件 reason 中的专业状态机词汇翻译为普通投资者易懂的表述。 */
export function humanizeReason(reason?: string | null): string {
  if (!reason) return ''
  return reason
    .replace(/底部武装失效/g, '退出底部观察区')
    .replace(/顶部武装失效/g, '退出顶部警戒区')
    .replace(/武装失效/g, '解除观察/警戒')
    .replace(/底部武装/g, '进入底部观察区')
    .replace(/顶部武装/g, '进入顶部警戒区')
    .replace(/武装/g, '预备观察')
    .replace(/冷却解除/g, '结束静默期')
    .replace(/冷却/g, '静默期')
}

export function pct(x: number | null | undefined, digits = 1) {
  if (x === null || x === undefined) return '—'
  return `${x > 0 ? '+' : ''}${(x * 100).toFixed(digits)}%`
}
