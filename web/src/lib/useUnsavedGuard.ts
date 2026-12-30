import { useEffect } from 'react'

export type RegisterUnsavedGuard = (guard: (() => string) | null) => void

export function useUnsavedGuard(active: boolean, message: string, register: RegisterUnsavedGuard) {
  useEffect(() => {
    if (!active) return
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    register(() => message)
    window.addEventListener('beforeunload', warn)
    return () => {
      register(null)
      window.removeEventListener('beforeunload', warn)
    }
  }, [active, message, register])
}
