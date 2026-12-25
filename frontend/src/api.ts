import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import type { Session, User } from '@/types'

/** HTTP client of the backend. It adds the token and renews it once when it expired. */
export const api = axios.create({ baseURL: '/api' })

const KEY = 'session'

export function readSession(): Session | null {
  try {
    const session = JSON.parse(localStorage.getItem(KEY) ?? 'null') as Session | null
    return session?.token && session.user ? session : null
  } catch {
    return null
  }
}

let onChange: (session: Session | null) => void = () => {}

export function onSessionChange(callback: typeof onChange) {
  onChange = callback
}

export function saveSession(session: Session | null) {
  if (session) localStorage.setItem(KEY, JSON.stringify(session))
  else localStorage.removeItem(KEY)
  onChange(session)
}

let renewal: Promise<string | null> | null = null
let passwordChange: Promise<void> | null = null

/** Returns a new access token, or null when the user has to sign in again. */
export function renewToken(): Promise<string | null> {
  renewal ??= (async () => {
    const session = readSession()
    if (!session) return null
    try {
      const { data } = await axios.post<Session>('/api/auth/refresh', { refresh_token: session.refresh_token })
      saveSession(data)
      return data.token
    } catch (e) {
      // Only a refusal ends the session, not a server that cannot be reached.
      if (e instanceof AxiosError && e.response?.status === 401) {
        // A password change here or in another tab ends the old session everywhere,
        // perhaps before this tab has the new one.
        await passwordChange?.catch(() => {})
        const current = readSession()
        if (current && current.refresh_token !== session.refresh_token) return current.token
        saveSession(null)
        return null
      }
      throw e
    }
  })().finally(() => {
    renewal = null
  })
  return renewal
}

/** Changes the password. The server ends all sessions and gives this browser a new one. */
export async function changePassword(current: string, password: string) {
  // Requests to /auth/ are not repeated with a new token, so get one before.
  if (!(await renewToken())) throw new Error('Your session has ended. Please sign in again.')
  passwordChange = api
    .post<Session>('/auth/password', { current_password: current, new_password: password })
    .then(({ data }) => saveSession(data))
    .finally(() => {
      passwordChange = null
    })
  await passwordChange
}

/** Makes a new recovery code; the one before stops working. */
export async function makeRecoveryCode(current: string): Promise<string> {
  if (!(await renewToken())) throw new Error('Your session has ended. Please sign in again.')
  const { data } = await api.post<{ recovery_code: string; recovery_code_at: string }>('/auth/recovery-code', { current_password: current })
  const session = readSession()
  if (session) saveSession({ ...session, user: { ...session.user, recovery_code_at: data.recovery_code_at } })
  return data.recovery_code
}

/** Asks for the account again. Another browser may have made a recovery code. */
export async function refreshUser() {
  const { data } = await api.get<User>('/me')
  const session = readSession()
  if (session?.user.id === data.id) saveSession({ ...session, user: data })
}

api.interceptors.request.use((config) => {
  const session = readSession()
  if (session) config.headers.Authorization = `Bearer ${session.token}`
  return config
})

api.interceptors.response.use(undefined, async (error: AxiosError) => {
  const config = error.config as (InternalAxiosRequestConfig & { retried?: boolean }) | undefined
  if (error.response?.status === 401 && config && !config.retried && !config.url?.startsWith('/auth/')) {
    config.retried = true
    if (await renewToken()) return api(config)
  }
  throw error
})

/** The message of the server, or one that fits the problem. */
export function errorText(e: unknown): string {
  if (e instanceof AxiosError) {
    const message = (e.response?.data as { error?: string } | undefined)?.error
    return message ?? 'The server cannot be reached. Please try again.'
  }
  return e instanceof Error ? e.message : 'Something went wrong.'
}
