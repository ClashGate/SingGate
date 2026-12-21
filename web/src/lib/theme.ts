import type { ThemeMode } from './types'

const STORAGE_KEY = 'singgate_theme'

export function loadSavedTheme(): ThemeMode {
  try {
    if (localStorage.getItem(STORAGE_KEY) === 'dark') return 'dark'
  } catch {}
  return 'default'
}

export function applyTheme(theme: ThemeMode): void {
  try { localStorage.setItem(STORAGE_KEY, theme) } catch {}
  if (theme === 'dark') document.documentElement.dataset.theme = 'dark'
  else delete document.documentElement.dataset.theme
}
