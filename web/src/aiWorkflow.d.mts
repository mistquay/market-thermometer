import type { ResearchDocument } from './ResearchReport'

export function buyCodes(orders: { code: string; side: string }[] | null | undefined): string[]
export function documentText(doc: ResearchDocument | null | undefined, max?: number): string
export const SCREEN_LEVELS: Record<'red' | 'yellow' | 'green', { label: string; dot: string; className: string }>
export function screenLevel(level: string): { label: string; dot: string; className: string }
export const SCREEN_REASON_KINDS: Record<string, string>
export function reasonKindLabel(kind: string): string
export function compactMetrics(value: unknown, depth?: number): unknown
