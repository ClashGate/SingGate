import { useEffect, useState } from 'react'
import { Server, Timer } from 'lucide-react'

export function ClusterTarget({ label, address }: { label: string; address?: string }) {
  return (
    <div className="sg-cluster-target">
      <Server size={18} aria-hidden />
      <div className="min-w-0">
        <strong dir="auto">{label}</strong>
        {address && address !== label && <div dir="ltr">{address}</div>}
      </div>
    </div>
  )
}

export function TaskProgress({ message, elapsed = 0 }: { message: string; elapsed?: number }) {
  // Keep advancing between deployment polls. A restored task may already be minutes old.
  const [started, setStarted] = useState(() => Date.now() - elapsed * 1000)
  const [seconds, setSeconds] = useState(elapsed)
  useEffect(() => {
    const serverStart = Date.now() - elapsed * 1000
    setStarted((prev) => (serverStart < prev - 1000 ? serverStart : prev))
    setSeconds((prev) => Math.max(prev, elapsed))
  }, [elapsed])
  useEffect(() => {
    const timer = window.setInterval(() => setSeconds(Math.floor((Date.now() - started) / 1000)), 1000)
    return () => window.clearInterval(timer)
  }, [started])
  const duration = Math.max(elapsed, seconds)
  return (
    <div className="sg-task-progress">
      <div className="flex items-start gap-3 justify-between">
        <span role="status">{message}</span>
        <span role="timer" dir="ltr"><Timer size={14} aria-hidden />
          {String(Math.floor(duration / 60)).padStart(2, '0')}:{String(duration % 60).padStart(2, '0')}
        </span>
      </div>
      <div className="sg-task-track" role="progressbar" aria-label={message} />
    </div>
  )
}
