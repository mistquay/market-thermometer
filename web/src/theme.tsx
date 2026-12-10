import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import { readStorage, writeStorage } from './safeStorage'
import { nextThemePreference, parseThemePreference, resolveTheme, SYSTEM_LIGHT_QUERY, THEME_STORAGE_KEY, type Theme, type ThemePreference } from './themeMode'

export type { Theme, ThemePreference } from './themeMode'

type ThemeCtx = {
  /** 实际生效的主题（跟随系统时为系统当前的深浅色）。 */
  theme: Theme
  /** 用户选择的偏好，可能是 'system'。 */
  preference: ThemePreference
  setTheme: (t: Theme) => void
  setPreference: (p: ThemePreference) => void
  /** 深浅色互切（结果是明确的深色或浅色偏好）。 */
  toggleTheme: () => void
  /** 深色 → 浅色 → 跟随系统 循环。 */
  cyclePreference: () => void
}

function systemQuery(): MediaQueryList | null {
  try {
    return typeof window.matchMedia === 'function' ? window.matchMedia(SYSTEM_LIGHT_QUERY) : null
  } catch {
    return null
  }
}

function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme
  document.documentElement.style.colorScheme = theme
}

const Ctx = createContext<ThemeCtx>({
  theme: 'dark',
  preference: 'dark',
  setTheme: () => {},
  setPreference: () => {},
  toggleTheme: () => {},
  cyclePreference: () => {},
})

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [preference, setPreferenceState] = useState<ThemePreference>(() => parseThemePreference(readStorage(THEME_STORAGE_KEY)))
  const [systemLight, setSystemLight] = useState(() => systemQuery()?.matches ?? false)
  const theme = resolveTheme(preference, systemLight)

  // 跟随系统：监听 prefers-color-scheme 变化。
  useEffect(() => {
    const media = systemQuery()
    if (!media) return
    const onChange = () => setSystemLight(media.matches)
    media.addEventListener('change', onChange)
    return () => media.removeEventListener('change', onChange)
  }, [])

  useEffect(() => { applyTheme(theme) }, [theme])
  // 存的是偏好而不是解析后的主题，否则“跟随系统”在下次打开时会变成固定的深色或浅色。
  useEffect(() => { writeStorage(THEME_STORAGE_KEY, preference) }, [preference])

  const setPreference = useCallback((p: ThemePreference) => setPreferenceState(p), [])
  const setTheme = useCallback((t: Theme) => setPreferenceState(t), [])
  const toggleTheme = useCallback(() => setPreferenceState(theme === 'dark' ? 'light' : 'dark'), [theme])
  const cyclePreference = useCallback(() => setPreferenceState(nextThemePreference), [])

  return <Ctx.Provider value={{ theme, preference, setTheme, setPreference, toggleTheme, cyclePreference }}>{children}</Ctx.Provider>
}

export function useTheme() {
  return useContext(Ctx)
}
