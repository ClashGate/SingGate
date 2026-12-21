import type { ThemeMode } from './types'

const STORAGE_KEY = 'singgate_theme'

export function loadSavedTheme(): ThemeMode {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    if (v === 'dark' || v === 'liquid') return v
  } catch {}
  return 'default'
}

export function applyTheme(theme: ThemeMode): void {
  try {
    localStorage.setItem(STORAGE_KEY, theme)
  } catch {}
  if (theme === 'default') {
    delete document.documentElement.dataset.theme
  } else {
    document.documentElement.dataset.theme = theme
  }
}
