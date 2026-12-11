// v4 P13：术语“用当前这只举个例子”（方案 8.4）。纯函数，可被 node --test 直接导入。
// 能举例的术语与服务端 internal/web/insight_term.go 的 termExampleTerms 一致：只收能拿到个股数据的术语。
import type { AIPageContext } from '../aiChat.ts'

export const TERM_EXAMPLE_KEYS: readonly string[] = [
  'peTTM', 'pb', 'valuationPct', 'pct5y', 'dividendYield', 'roe', 'totalMv', 'prevClose', 'turnoverValue', 'movingAverage', 'industry',
]

/** 当前页面有一只 A 股或场内基金、且这个术语能举例时，返回解读接口的 subject（术语键:代码），否则返回空串。 */
export function termExampleSubject(term: string, ctx: AIPageContext | null | undefined): string {
  if (!TERM_EXAMPLE_KEYS.includes(term)) return ''
  const code = ctx?.code ?? ''
  if (!/^\d{6}$/.test(code)) return ''
  if (ctx?.kind && ctx.kind !== 'stock' && ctx.kind !== 'fund') return ''
  return `${term}:${code}`
}
