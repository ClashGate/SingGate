import { createContext, useContext, type ReactNode } from 'react'
import type { ThemeMode } from './types'

const ThemeModeContext = createContext<ThemeMode>('default')

export function ThemeModeProvider({ mode, children }: { mode: ThemeMode; children: ReactNode }) {
  return <ThemeModeContext.Provider value={mode}>{children}</ThemeModeContext.Provider>
}

export function useThemeMode(): ThemeMode {
  return useContext(ThemeModeContext)
}

export function useLiquidTheme(): boolean {
  return useContext(ThemeModeContext) === 'liquid'
}
