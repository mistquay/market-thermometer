// P10-B1：「AI 投研配置」Tab 的纯逻辑。密钥只进不出：表单里的 apiKey 只保存用户新输入的值，
// 从不回填掩码；保存请求体只在用户输入新密钥或点击清空时携带密钥字段。
import type { AIConfig, AIConfigResp, AIConfigSaveBody, AIProbeBody, AIToolsResp, AppConfig } from './api'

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

/** OpenAI 兼容服务商预设（地址通常以 /v1 结尾）。needsKey=false 表示本地服务无需密钥。 */
export const AI_PRESETS: AIPreset[] = [
  { id: 'openai', label: 'OpenAI', baseUrl: 'https://api.openai.com/v1', model: 'gpt-4o-mini', needsKey: true },
  { id: 'deepseek', label: 'DeepSeek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat', needsKey: true },
  { id: 'dashscope', label: '通义千问（DashScope）', baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus', needsKey: true },
  { id: 'zhipu', label: '智谱 GLM', baseUrl: 'https://open.bigmodel.cn/api/paas/v4', model: 'glm-4-flash', needsKey: true },
  { id: 'ollama', label: '本地 Ollama', baseUrl: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:7b', needsKey: false },
  { id: 'custom', label: '自定义', baseUrl: '', model: '', needsKey: true },
]

export const AI_DEFAULTS: { timeoutSec: number; temperature: number; maxToolSteps: number; dailyLimit: number } = { timeoutSec: 60, temperature: 0.2, maxToolSteps: 8, dailyLimit: 100 }

const num = (value: unknown, fallback: number): number => (Number.isFinite(Number(value)) && value !== '' && value !== null ? Number(value) : fallback)

/** 从 GET /api/ai/config 响应读取表单（apiKey 恒为空串，只用于新输入）。 */
export function readAIForm(resp: AIConfigResp | null | undefined): AIForm {
  const cfg: Partial<AIConfig> = resp?.config ?? {}
  return {
    enabled: cfg.enabled === true,
    provider: cfg.provider || 'custom',
    baseUrl: cfg.baseUrl ?? '',
    model: cfg.model ?? '',
    apiKey: '',
    clearApiKey: false,
    timeoutSec: num(cfg.timeoutSec, AI_DEFAULTS.timeoutSec) || AI_DEFAULTS.timeoutSec,
    temperature: num(cfg.temperature, AI_DEFAULTS.temperature),
    maxToolSteps: num(cfg.maxToolSteps, AI_DEFAULTS.maxToolSteps) || AI_DEFAULTS.maxToolSteps,
    dailyLimit: num(cfg.dailyLimit, AI_DEFAULTS.dailyLimit) || AI_DEFAULTS.dailyLimit,
    useProxy: cfg.useProxy === true,
    newsLlmTags: resp?.newsLlmTags === true,
  }
}

/**
 * API Key 输入框的属性。value 只来自用户本次输入（form.apiKey，readAIForm 恒置空），
 * 已保存密钥的掩码只出现在占位文字里，绝不进入输入框的值（否则再次保存会把掩码当成新密钥）。
 */
export function apiKeyInputProps(resp: Pick<AIConfigResp, 'apiKeySet' | 'apiKeyMask'>, form: Pick<AIForm, 'apiKey' | 'clearApiKey'>, needsKey: boolean): { value: string; disabled: boolean; placeholder: string } {
  return {
    value: form.apiKey,
    disabled: form.clearApiKey,
    placeholder: resp.apiKeySet ? `${resp.apiKeyMask ?? '***'}（留空保持不变）` : needsKey ? 'sk-...' : '可留空',
  }
}

/** 套用预设：填地址与模型；custom 保留当前填写。不碰密钥输入。 */
export function applyPreset(form: AIForm, presetId: string): AIForm {
  const preset = AI_PRESETS.find(p => p.id === presetId)
  if (!preset) return form
  if (preset.id === 'custom') return { ...form, provider: 'custom' }
  return { ...form, provider: preset.id, baseUrl: preset.baseUrl, model: preset.model }
}

export function presetOf(form: AIForm): AIPreset {
  return AI_PRESETS.find(p => p.id === form.provider) ?? AI_PRESETS[AI_PRESETS.length - 1]
}

const hostOf = (raw: string | null | undefined) => {
  try {
    const u = new URL(String(raw ?? '').trim())
    return `${u.protocol}//${u.host}`.toLowerCase()
  } catch {
    return ''
  }
}

/** 与已保存地址相比是否换了主机（换主机时已存密钥不会沿用，须重新填写或清空）。 */
export function hostChanged(form: AIForm, savedBaseUrl: string | null | undefined): boolean {
  if (!savedBaseUrl || !form.baseUrl) return false
  return hostOf(form.baseUrl) !== hostOf(savedBaseUrl)
}

/** 前端校验：返回错误文本或空串。 */
export function validateAIForm(form: AIForm): string {
  const base = String(form.baseUrl ?? '').trim()
  if (base) {
    let u: URL
    try {
      u = new URL(base)
    } catch {
      return '模型地址格式不正确，应形如 https://api.deepseek.com/v1'
    }
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return '模型地址只支持 http/https'
    if (u.username || u.password) return '模型地址不能包含账号口令，请把密钥填在 API Key 栏'
    if (u.search || u.hash) return '模型地址不能带查询参数'
  }
  if (form.enabled && (!base || !String(form.model ?? '').trim())) return '开启 AI 投研前请填写模型地址与模型名'
  if (!(form.timeoutSec >= 1 && form.timeoutSec <= 600)) return '超时须在 1–600 秒之间'
  if (!(form.temperature >= 0 && form.temperature <= 2)) return '温度须在 0–2 之间'
  if (!(form.maxToolSteps >= 1 && form.maxToolSteps <= 20)) return '最大工具步数须在 1–20 之间'
  if (!(form.dailyLimit >= 1 && form.dailyLimit <= 100000)) return '每日配额须在 1–100000 之间'
  if (String(form.apiKey ?? '').includes('***')) return '请输入完整的 API Key（不要粘贴掩码）'
  return ''
}

/** PUT /api/ai/config 请求体：密钥只在新输入或清空时携带。 */
export function aiSaveBody(form: AIForm): AIConfigSaveBody {
  const body: AIConfigSaveBody = {
    enabled: !!form.enabled,
    provider: form.provider === 'custom' ? 'custom' : form.provider,
    baseUrl: String(form.baseUrl ?? '').trim(),
    model: String(form.model ?? '').trim(),
    timeoutSec: Number(form.timeoutSec),
    temperature: Number(form.temperature),
    maxToolSteps: Number(form.maxToolSteps),
    dailyLimit: Number(form.dailyLimit),
    useProxy: !!form.useProxy,
    newsLlmTags: !!form.newsLlmTags,
  }
  const key = String(form.apiKey ?? '').trim()
  if (form.clearApiKey) body.clearApiKey = true
  else if (key) body.apiKey = key
  return body
}

/** POST /api/ai/test 请求体：用当前表单（未保存）测试；未输入密钥时由后端按同主机规则复用已存密钥。 */
export function aiProbeBody(form: AIForm): AIProbeBody {
  const body: AIProbeBody = { baseUrl: String(form.baseUrl ?? '').trim(), model: String(form.model ?? '').trim(), useProxy: !!form.useProxy }
  const key = String(form.apiKey ?? '').trim()
  if (key && !form.clearApiKey) body.apiKey = key
  return body
}

/** 把 AI 保存结果写回设置页共享 AppConfig 快照，避免其他卡片用旧快照整份保存时回滚 AI 设置。 */
export function withSavedAI(latest: AppConfig, resp: AIConfigResp): AppConfig {
  if (!latest || !resp?.config) return latest
  return { ...latest, ai: { ...resp.config }, news: { ...latest.news, llmTags: resp.newsLlmTags === true } }
}

const SOURCE_LABEL: Record<string, string> = { db: '设置页配置', env: '环境变量 MT_RESEARCH_AI_*（回退）', none: '未生效' }

/** 当前生效状态的一行说明。 */
export function aiStatusText(resp: AIConfigResp | null | undefined): string {
  const st = resp?.status
  if (!st) return ''
  if (!st.effectiveConfigured) return st.reason ? `未生效：${st.reason}` : '未生效'
  return `已生效 · 来源：${SOURCE_LABEL[st.source] ?? st.source} · 模型 ${st.effectiveModel ?? ''}`
}

/** mcpServers JSON 片段（Antigravity / Cursor / Claude Desktop 通用格式）。 */
export function mcpServersJSON(resp: AIToolsResp | null | undefined): string {
  if (!resp) return ''
  const name = resp.serverName || 'market-thermometer'
  return JSON.stringify({ mcpServers: { [name]: { command: resp.command, args: resp.args ?? [] } } }, null, 2)
}

const shellQuote = (value: string) => (/^[A-Za-z0-9_./:\-]+$/.test(value) ? value : `"${String(value).replace(/"/g, '\\"')}"`)

/** Claude Code 一行添加命令。 */
export function claudeCodeCommand(resp: AIToolsResp | null | undefined): string {
  if (!resp) return ''
  const name = resp.serverName || 'market-thermometer'
  return ['claude', 'mcp', 'add', name, '--', resp.command, ...(resp.args ?? [])].map(shellQuote).join(' ')
}
