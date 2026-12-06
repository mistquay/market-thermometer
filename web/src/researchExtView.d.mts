import type { CYQData, ResearchConsensus, ResearchPart } from './api'
export const RESEARCH_TABS: { key: 'cyq' | 'reports' | 'qa' | 'lhb' | 'announcements'; label: string }[]
export function safeHref(raw: string | null | undefined): string
export function pct(value: number | null | undefined, digits?: number): string
export function price(value: number | null | undefined, digits?: number): string
export function yuan(value: number | null | undefined): string
export function cyqRows(cyq: CYQData | null | undefined): [string, string][]
export function cyqBars(cyq: CYQData | null | undefined, maxRows?: number): { price: number; weight: number; width: number; profit: boolean }[]
export function consensusText(consensus: ResearchConsensus | null | undefined): string
export function partError(part: ResearchPart | null | undefined): string
