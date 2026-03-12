import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import axios from 'axios'
import type { User, AuthTokens } from '@/types'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const token = ref<string | null>(localStorage.getItem('token'))
  const refreshToken = ref<string | null>(localStorage.getItem('refresh_token'))

  const isAuthenticated = computed(() => !!token.value)

  async function login(email: string, password: string): Promise<void> {
    const { data } = await axios.post<AuthTokens>('/api/auth/login', { email, password })
    setTokens(data.token, data.refresh_token)
  }

  async function register(email: string, password: string, name: string): Promise<void> {
    const { data } = await axios.post('/api/auth/register', { email, password, name })
    setTokens(data.token, data.refresh_token)
  }

  function setTokens(accessToken: string, refresh: string) {
    token.value = accessToken
    refreshToken.value = refresh
    localStorage.setItem('token', accessToken)
    localStorage.setItem('refresh_token', refresh)
    axios.defaults.headers.common['Authorization'] = `Bearer ${accessToken}`
  }

  async function fetchUser(): Promise<void> {
    if (!token.value) return
    axios.defaults.headers.common['Authorization'] = `Bearer ${token.value}`
    const { data } = await axios.get<User>('/api/me')
    user.value = data
  }

  async function refreshAccessToken(): Promise<void> {
    if (!refreshToken.value) throw new Error('No refresh token')
    const { data } = await axios.post<{ token: string }>('/api/auth/refresh', {
      refresh_token: refreshToken.value,
    })
    token.value = data.token
    localStorage.setItem('token', data.token)
    axios.defaults.headers.common['Authorization'] = `Bearer ${data.token}`
  }

  function logout() {
    user.value = null
    token.value = null
    refreshToken.value = null
    localStorage.removeItem('token')
    localStorage.removeItem('refresh_token')
    delete axios.defaults.headers.common['Authorization']
  }

  function loginWithGoogle() {
    window.location.href = '/api/auth/google'
  }

  return {
    user,
    token,
    isAuthenticated,
    login,
    register,
    fetchUser,
    refreshAccessToken,
    logout,
    loginWithGoogle,
  }
})
