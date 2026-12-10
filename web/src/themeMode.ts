// WP-8 U15：主题偏好（深色 / 浅色 / 跟随系统）的纯逻辑。index.html 的防闪屏脚本必须与这里保持同一套规则：
// 存储里是 'light' / 'dark' / 'system' 之一就用它，否则按深色；'system' 读 prefers-color-scheme，
// 只有系统明确为浅色时才用浅色（不支持 matchMedia 时按深色）。
export type Theme = 'dark' | 'light'
export type ThemePreference = Theme | 'system'

export const THEME_STORAGE_KEY = 'mt-theme'
export const THEME_PREFERENCES: readonly ThemePreference[] = ['dark', 'light', 'system']
export const SYSTEM_LIGHT_QUERY = '(prefers-color-scheme: light)'

export const THEME_PREFERENCE_LABEL: Record<ThemePreference, string> = { dark: '深色', light: '浅色', system: '跟随系统' }

export function parseThemePreference(raw: unknown): ThemePreference {
  return (THEME_PREFERENCES as readonly unknown[]).includes(raw) ? (raw as ThemePreference) : 'dark'
}

export function resolveTheme(preference: ThemePreference, systemLight: boolean): Theme {
  return preference === 'system' ? (systemLight ? 'light' : 'dark') : preference
}

/** 顶栏按钮的循环顺序：深色 → 浅色 → 跟随系统 → 深色。 */
export function nextThemePreference(preference: ThemePreference): ThemePreference {
  return THEME_PREFERENCES[(THEME_PREFERENCES.indexOf(preference) + 1) % THEME_PREFERENCES.length]
}
