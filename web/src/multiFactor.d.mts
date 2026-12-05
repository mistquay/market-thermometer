import type { MultiFactorSpec, MultiFactorSummary } from './api'
export const MF_FACTORS: [string, string][]
export function defaultMultiFactorSpec(now?: Date): MultiFactorSpec
export function cleanWeights(weights: Record<string, number> | undefined): Record<string, number>
export function prefillFromScreener(factorWeights: Record<string, number> | undefined, amtMin: string | number | undefined): Partial<MultiFactorSpec>
export function multiFactorHref(prefill?: Partial<MultiFactorSpec>): string
export function parsePrefill(raw: string | null | undefined): Partial<MultiFactorSpec> | undefined
export function totalWeight(weights: Record<string, number> | undefined): number
export function summaryTiles(s: MultiFactorSummary | undefined): [string, string][]
