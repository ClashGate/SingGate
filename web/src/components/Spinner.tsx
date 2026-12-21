import { Loader2 } from 'lucide-react'

interface SpinnerProps {
  size?: number
  className?: string
}

export function Spinner({ size = 14, className = '' }: SpinnerProps) {
  return <Loader2 size={size} className={`animate-spin shrink-0 ${className}`} aria-hidden="true" />
}
