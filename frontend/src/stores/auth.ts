import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api, onSessionChange, readSession, saveSession } from '@/api'
import type { Session } from '@/types'

export const useAuthStore = defineStore('auth', () => {
  const session = ref<Session | null>(readSession())
  onSessionChange((s) => (session.value = s))

  const user = computed(() => session.value?.user ?? null)
  const isAuthenticated = computed(() => session.value !== null)

  async function login(email: string, password: string) {
    const { data } = await api.post<Session>('/auth/login', { email, password })
    saveSession(data)
  }

  async function register(email: string, password: string, name: string) {
    const { data } = await api.post<Session>('/auth/register', { email, password, name })
    saveSession(data)
  }

  function logout() {
    saveSession(null)
  }

  return { user, isAuthenticated, login, register, logout }
})
