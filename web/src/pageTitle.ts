// WP-8 U14：每个页面设置 document.title，多个标签页时能分清。
import { pageMeta } from './navigationModel.ts'

export const APP_TITLE = '脉图投研'

export function pageTitle(path: string, authenticated = true): string {
  if (!authenticated) return APP_TITLE
  const label = pageMeta(path)?.label
  return label ? `${label} · ${APP_TITLE}` : APP_TITLE
}
