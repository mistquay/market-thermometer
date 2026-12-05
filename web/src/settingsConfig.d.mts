import type { AppConfig, AppConfigSaveResp } from './api'

export type PerpForm = { enabled: boolean; venues: string[]; symbolsText: string }
export type NetworkDraft = { httpProxy: string; listen: string; backfillStart: string; allowedHosts: string }
export const PERP_VENUES: string[]
export const DEFAULT_PERP_SYMBOLS: string[]
export function mergeConfigSection(latest: AppConfig, patch: Partial<AppConfig>): AppConfig
export function withNetworkDraft(latest: AppConfig, draft: NetworkDraft): AppConfig
export function parseList(text: string | null | undefined, upper?: boolean): string[]
export function readPerpForm(cfg: AppConfig | null | undefined): PerpForm
export function validatePerpForm(form: PerpForm): string
export function withCryptoPerp(latest: AppConfig, form: PerpForm): AppConfig
export function saveResultMessage(resp: Pick<AppConfigSaveResp, 'warnings' | 'restartRequired' | 'restartKeys'> | null | undefined, okText: string): { level: 'error' | 'info' | 'success'; text: string }
