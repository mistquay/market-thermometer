export type AIPageContext = {
  page?: string
  kind?: string
  code?: string
  accountId?: number
  portfolioId?: number
  symbol?: string
}

export type ChatTool = {
  callId: string
  step: number
  tool: string
  args: string
  ok?: boolean
  error?: string
  durationMs?: number
  running: boolean
}

export function createSSEParser(onEvent: (name: string, data: Record<string, unknown>) => void): { push(chunk: string): void; end(): void }
export function publishAIContext(page: string, ctx: AIPageContext | null | undefined): void
export function aiPageContext(hash: string | null | undefined): AIPageContext
export function describeAIContext(ctx: AIPageContext | null | undefined): string
export function quickPrompts(ctx: AIPageContext | null | undefined): string[]
export const PRESET_CARDS: { title: string; prompt: string }[]
export const TOOL_LABELS: Record<string, string>
export function toolLabel(name: string): string
export function noteTarget(ctx: AIPageContext | null | undefined): string
export function conversationMarkdown(title: string, messages: { role: string; content: string; tools?: { tool: string; ok?: boolean }[] }[], exportedAt?: string): string
export function normalizeToolCalls(raw: unknown): ChatTool[]
