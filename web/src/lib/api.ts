import type { ApiResult, CertTaskStatus, ClientState, SessionResponse, UpgradeStatus } from './types'

export class ApiError extends Error {
  status: number
  code: string
  params?: Record<string, string | number>
  detail?: string

  constructor(status: number, code: string, params?: Record<string, string | number>, detail?: string) {
    super(code)
    this.status = status
    this.code = code
    this.params = params
    this.detail = detail
  }
}

async function getJson<T>(url: string, timeoutMs = 15000, checkAuth = true): Promise<T> {
  const ctrl = new AbortController()
  const timer = window.setTimeout(() => ctrl.abort(), timeoutMs)
  try {
    const res = await fetch(url, {
      credentials: 'same-origin',
      cache: 'no-store',
      headers: { Accept: 'application/json' },
      signal: ctrl.signal,
    })
    if (checkAuth && res.status === 401) throw new ApiError(401, 'session_expired')
    if (!res.ok) throw new ApiError(res.status, 'internal_error')
    return (await res.json()) as T
  } finally {
    window.clearTimeout(timer)
  }
}

export function fetchSession(): Promise<SessionResponse> {
  return getJson<SessionResponse>('/api/session', 15000, false)
}

export function fetchState(): Promise<ClientState> {
  return getJson<ClientState>('/api/state', 15000)
}

export function fetchCertTask(): Promise<CertTaskStatus> {
  return getJson<CertTaskStatus>('/api/cert/task', 15000)
}

// Background sing-box core update task (same shape as the certificate task).
export function fetchCoreTask(): Promise<CertTaskStatus> {
  return getJson<CertTaskStatus>('/api/core/task', 15000)
}

// Detached panel upgrade; the request fails while the panel restarts.
export function fetchUpgradeStatus(): Promise<UpgradeStatus> {
  return getJson<UpgradeStatus>('/api/upgrade-status', 8000)
}

export async function postApi(
  url: string,
  body: Record<string, unknown> = {},
  csrf?: string,
  timeoutMs = 120000
): Promise<ApiResult> {
  const ctrl = new AbortController()
  const timer = window.setTimeout(() => ctrl.abort(), timeoutMs)
  try {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      Accept: 'application/json',
    }
    if (csrf) headers['X-CSRF-Token'] = csrf

    const res = await fetch(url, {
      method: 'POST',
      credentials: 'same-origin',
      cache: 'no-store',
      headers,
      body: JSON.stringify(body),
      signal: ctrl.signal,
    })

    let data: ApiResult | null = null
    try {
      data = (await res.json()) as ApiResult
    } catch {
      data = null
    }

    if (res.status === 401) {
      throw new ApiError(401, data?.code || 'session_expired', data?.params, data?.detail)
    }
    if (!data) {
      throw new ApiError(res.status, res.ok ? 'ok' : 'internal_error')
    }
    return data
  } finally {
    window.clearTimeout(timer)
  }
}
