import type { CustomSpec, CustomTarget } from './api'
export function normalizeCryptoSymbol(value: string): string
export function cryptoTarget(symbol: string, venue?: string, market?: string): CustomTarget | null
export const CRYPTO_UNSUPPORTED_RULES: string[]
export function cryptoRuleIssues(spec: Pick<CustomSpec, 'target' | 'buyRules' | 'sellRules'> | null | undefined): string[]
export const CRYPTO_BACKTEST_NOTE: string
