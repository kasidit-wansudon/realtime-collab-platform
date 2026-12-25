import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api, onSessionChange, readSession, saveSession } from '@/api'
import type { Session } from '@/types'

export const useAuthStore = defineStore('auth', () => {
  const session = ref<Session | null>(readSession())
  onSessionChange((s) => (session.value = s))

  const user = computed(() => session.value?.user ?? null)
  const isAuthenticated = computed(() => session.value !== null)

  /** An account from before there were recovery codes. Unknown until the server has said it. */
  const needsCode = computed(() => user.value?.recovery_code_at === null)

  /** Starts a session. A new recovery code is returned and never stored in the browser. */
  async function start(path: string, body: Record<string, string>): Promise<string> {
    const { data } = await api.post<Session & { recovery_code?: string }>(path, body)
    const { recovery_code = '', ...started } = data
    saveSession(started)
    return recovery_code
  }

  const login = (email: string, password: string) => start('/auth/login', { email, password })

  const register = (email: string, password: string, name: string) => start('/auth/register', { email, password, name })

  const recover = (email: string, code: string, password: string) =>
    start('/auth/recover', { email, recovery_code: code, new_password: password })

  function logout() {
    saveSession(null)
  }

  return { user, isAuthenticated, needsCode, login, register, recover, logout }
})
