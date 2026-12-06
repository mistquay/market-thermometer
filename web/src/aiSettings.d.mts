import type { AIConfigResp, AIConfigSaveBody, AIProbeBody, AIToolsResp, AppConfig } from './api'

export type AIPreset = { id: string; label: string; baseUrl: string; model: string; needsKey: boolean }
export type AIForm = {
  enabled: boolean
  provider: string
  baseUrl: string
  model: string
  apiKey: string
  clearApiKey: boolean
  timeoutSec: number
  temperature: number
  maxToolSteps: number
  dailyLimit: number
  useProxy: boolean
  newsLlmTags: boolean
}
export const AI_PRESETS: AIPreset[]
export const AI_DEFAULTS: { timeoutSec: number; temperature: number; maxToolSteps: number; dailyLimit: number }
export function readAIForm(resp: AIConfigResp | null | undefined): AIForm
export function applyPreset(form: AIForm, presetId: string): AIForm
export function presetOf(form: AIForm): AIPreset
export function hostChanged(form: AIForm, savedBaseUrl: string | null | undefined): boolean
export function validateAIForm(form: AIForm): string
export function aiSaveBody(form: AIForm): AIConfigSaveBody
export function aiProbeBody(form: AIForm): AIProbeBody
export function withSavedAI(latest: AppConfig, resp: AIConfigResp): AppConfig
export function aiStatusText(resp: AIConfigResp | null | undefined): string
export function mcpServersJSON(resp: AIToolsResp | null | undefined): string
export function claudeCodeCommand(resp: AIToolsResp | null | undefined): string
