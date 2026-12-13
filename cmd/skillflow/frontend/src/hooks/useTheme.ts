import { useState, useEffect } from 'react'

export const THEMES = ['titanium', 'forge', 'telemetry', 'blueprint'] as const

export type Theme = typeof THEMES[number]
export type ColorScheme = 'dark' | 'light'

const STORAGE_KEY = 'skillflow-theme-v3'
const V2_STORAGE_KEY = 'skillflow-theme-v2'
const LEGACY_STORAGE_KEY = 'skillflow-theme'

export const THEME_LABELS: Record<Theme, string> = {
  titanium: 'Titanium',
  forge: 'Forge',
  telemetry: 'Telemetry',
  blueprint: 'Blueprint',
}

export const THEME_SCHEMES: Record<Theme, ColorScheme> = {
  titanium: 'dark',
  forge: 'dark',
  telemetry: 'dark',
  blueprint: 'light',
}

export const THEME_SWATCHES: Record<Theme, { base: string; accent: string }> = {
  titanium: { base: '#090b0e', accent: '#38bdf8' },
  forge: { base: '#0b0b0d', accent: '#ff6a33' },
  telemetry: { base: '#04070b', accent: '#00e5ff' },
  blueprint: { base: '#eceff4', accent: '#0052ff' },
}

export function getThemeColorScheme(theme: Theme): ColorScheme {
  return THEME_SCHEMES[theme]
}

function isTheme(value: string | null): value is Theme {
  return value !== null && THEMES.includes(value as Theme)
}

type ThemeStorage = Pick<Storage, 'getItem'>

export function resolveInitialThemeFromStorage(storage: ThemeStorage): Theme {
  const stored = storage.getItem(STORAGE_KEY)
  if (isTheme(stored)) return stored

  const v2Stored = storage.getItem(V2_STORAGE_KEY)
  if (v2Stored === 'dark') return 'titanium'
  if (v2Stored === 'young' || v2Stored === 'light' || v2Stored === 'sport') return 'blueprint'

  const legacyStored = storage.getItem(LEGACY_STORAGE_KEY)
  if (legacyStored === 'light') return 'blueprint'
  if (legacyStored === 'dark') return 'titanium'

  return 'titanium'
}

function getInitialTheme(): Theme {
  return resolveInitialThemeFromStorage(localStorage)
}

export function getNextTheme(theme: Theme): Theme {
  const currentIndex = THEMES.indexOf(theme)
  return THEMES[(currentIndex + 1) % THEMES.length]
}

export function useTheme() {
  const [theme, setTheme] = useState<Theme>(getInitialTheme)

  useEffect(() => {
    const scheme = getThemeColorScheme(theme)
    document.documentElement.setAttribute('data-theme', theme)
    document.documentElement.setAttribute('data-color-scheme', scheme)
    document.documentElement.style.colorScheme = scheme
    localStorage.setItem(STORAGE_KEY, theme)
    localStorage.removeItem(V2_STORAGE_KEY)
    localStorage.removeItem(LEGACY_STORAGE_KEY)
  }, [theme])

  const cycleTheme = () => {
    setTheme(prev => getNextTheme(prev))
  }

  return { theme, setTheme, cycleTheme }
}
