import type { SimRiskRules } from './api'
export function parseCodeList(text: string): { codes: string[]; invalid: string[] }
export function formatCodeList(codes: string[] | undefined): string
export function riskSummary(rules: SimRiskRules | null | undefined): string[]
export const EMPTY_RISK_RULES: Readonly<SimRiskRules>
