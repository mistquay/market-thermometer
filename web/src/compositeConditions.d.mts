import type { CompositeCondition, CompositeMetric } from './api'
export type MetricMeta = { label: string; kinds: CompositeCondition['kind'][]; ops: CompositeCondition['op'][]; mode: 'realtime' | 'close' | 'perp'; thresholds?: [number, string][]; window?: boolean; venue?: boolean; note?: string }
export const OP_LABELS: Record<CompositeCondition['op'], string>
export const COMPOSITE_METRICS: Record<CompositeMetric, MetricMeta>
export const DEFAULT_NEWS_WINDOW_HOURS: number
export function metricMeta(metric: string): MetricMeta
export function metricOptions(condition: CompositeCondition): [CompositeMetric, string][]
export function opsFor(metric: string): CompositeCondition['op'][]
export function normalizeCondition(condition: CompositeCondition): CompositeCondition
export function isCloseMetric(metric: string): boolean
export function describeCondition(condition: CompositeCondition): string
export function isPerpMetric(metric: string): boolean
export const PERP_NOTE: string
export function perpAlertPreset(symbol: string, venue: string, kind?: 'overheat' | 'freeze'): { name: string; conditions: CompositeCondition[] }
