export type MdInline =
  | { type: 'text'; text: string }
  | { type: 'code'; text: string }
  | { type: 'strong'; children: MdInline[] }
  | { type: 'link'; href: string; text: string }

export type MdBlock =
  | { type: 'heading'; level: number; children: MdInline[] }
  | { type: 'paragraph'; lines: MdInline[][] }
  | { type: 'list'; ordered: boolean; start: number; items: MdInline[][] }
  | { type: 'code'; lang: string; text: string }
  | { type: 'table'; header: MdInline[][]; rows: MdInline[][][] }
  | { type: 'quote'; lines: MdInline[][] }
  | { type: 'hr' }

export const MAX_MARKDOWN_CHARS: number
export function safeHref(raw: string | null | undefined): string
export function parseInline(text: string, depth?: number): MdInline[]
export function parseMarkdown(input: string | null | undefined): MdBlock[]
