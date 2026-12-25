// @vitest-environment happy-dom
import { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, type App } from 'vue'
import { createMemoryHistory, createRouter, type Router, RouterView } from 'vue-router'
import { api, readSession, saveSession } from '@/api'
import type { User } from '@/types'
import HomeView from './HomeView.vue'
import LoginView from './LoginView.vue'
import RecoverView from './RecoverView.vue'

const NEW = 'ABCDE-FGHJK-MNPQR-STVWX'
const made = '2026-12-25T10:00:00Z'

/** What the server knows about the account. */
let user: User
let requests: { url: string; body: Record<string, string> }[]

async function adapter(config: InternalAxiosRequestConfig): Promise<AxiosResponse> {
  const answer = (status: number, data: unknown) => {
    const response = { status, data, config, headers: {}, statusText: '' } as AxiosResponse
    if (status < 400) return response
    throw new AxiosError('refused', undefined, config, null, response)
  }
  const url = String(config.url)
  const body = JSON.parse(String(config.data ?? '{}')) as Record<string, string>
  requests.push({ url, body })
  if (url === '/me') return answer(200, user)
  if (url === '/rooms') return answer(200, [])
  if (url === '/auth/login') return answer(200, { token: 't', refresh_token: 'r', user })
  if (url.endsWith('/auth/refresh')) return answer(200, { token: 't', refresh_token: 'r', user })
  if (url === '/auth/recovery-code' && body.current_password !== 'right') return answer(403, { error: 'the current password is wrong' })
  if (url === '/auth/recover' && body.recovery_code !== 'right code') return answer(401, { error: 'wrong email or recovery code' })
  user = { ...user, recovery_code_at: made }
  if (url === '/auth/recovery-code') return answer(201, { recovery_code: NEW, recovery_code_at: made })
  return answer(200, { token: 't', refresh_token: 'r', user, recovery_code: NEW })
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 20))
const text = () => document.body.textContent ?? ''
const input = (label: string) => {
  const found = [...document.querySelectorAll('label')].find((l) => l.textContent?.includes(label))?.querySelector('input')
  if (!found) throw new Error(`no field ${label}`)
  return found
}
function fill(label: string, value: string) {
  input(label).value = value
  input(label).dispatchEvent(new Event('input'))
}
async function press(name: string) {
  const found = [...document.querySelectorAll<HTMLElement>('button, a')].filter((b) => b.textContent?.trim() === name).at(-1)
  if (!found) throw new Error(`no button ${name}`)
  const form = found.closest('form')
  if (form && found.getAttribute('type') !== 'button') form.dispatchEvent(new Event('submit', { cancelable: true }))
  else found.click()
  await settle()
}

let app: App
let router: Router
const path = () => router.currentRoute.value.fullPath
async function open(address: string) {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: HomeView },
      { path: '/login', name: 'login', component: LoginView },
      { path: '/recover', name: 'recover', component: RecoverView },
      { path: '/join/:token', component: { render: () => 'JOINED' } },
    ],
  })
  await router.push(address)
  const page = document.createElement('div')
  document.body.append(page)
  app = createApp(RouterView).use(router).use(createPinia())
  app.mount(page)
  await settle()
}

beforeEach(async () => {
  const axios = (await import('axios')).default
  api.defaults.adapter = axios.defaults.adapter = adapter
  requests = []
  user = { id: 'u', email: 'alice@example.com', name: 'Alice', created_at: '', recovery_code_at: null }
  saveSession(null)
})
afterEach(() => {
  app.unmount()
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

it('shows the code once after signing up and keeps no copy in the browser', async () => {
  await open('/login?redirect=/join/abc')
  await press('Create one')
  fill('Name', 'Alice')
  fill('Email', 'alice@example.com')
  fill('Password', 'long enough')
  await press('Create account')
  expect(text()).toContain(NEW)
  expect(path()).toContain('/login')
  expect(readSession()?.token).toBe('t')
  expect(JSON.stringify({ ...localStorage })).not.toContain(NEW)
  await press('I have saved it')
  expect(path()).toBe('/join/abc')
  expect(text()).not.toContain(NEW)
})

it('asks before the page is left without saving the code', async () => {
  const confirm = vi.fn(() => false)
  vi.stubGlobal('confirm', confirm)
  const reload = () => !window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
  await open('/')
  await router.push('/recover')
  expect(reload()).toBe(false)
  fill('Email', 'alice@example.com')
  fill('Recovery code', 'right code')
  fill('New password', 'a new password')
  await press('Set password and sign in')

  expect(reload()).toBe(true)
  router.back()
  await settle()
  expect(confirm).toHaveBeenCalledOnce()
  expect(path()).toBe('/recover')
  expect(text()).toContain(NEW)

  await press('I have saved it')
  expect(confirm).toHaveBeenCalledOnce()
  expect(path()).toBe('/')
  expect(reload()).toBe(false)
})

it('gets back in with the code and shows the next one', async () => {
  await open('/login?redirect=/join/abc')
  await press('Forgot your password?')
  expect(path()).toBe('/recover?redirect=/join/abc')
  fill('Email', 'alice@example.com')
  fill('Recovery code', 'wrong code')
  fill('New password', 'a new password')
  await press('Set password and sign in')
  expect(text()).toContain('wrong email or recovery code')
  expect(readSession()).toBeNull()

  fill('Recovery code', 'right code')
  await press('Set password and sign in')
  expect(requests.at(-1)?.body).toEqual({ email: 'alice@example.com', recovery_code: 'right code', new_password: 'a new password' })
  expect(text()).toContain(NEW)
  expect(JSON.stringify({ ...localStorage })).not.toContain(NEW)
  await press('I have saved it')
  expect(path()).toBe('/join/abc')
})

it('asks an account from before to make a code', async () => {
  // This browser signed in before there were codes, so its copy of the account does not say.
  const { recovery_code_at: _, ...old } = user
  saveSession({ token: 't', refresh_token: 'r', user: old as User })
  await open('/')
  expect(text()).toContain('Your account has no recovery code yet')
  expect(text()).toContain('No recovery code yet')

  await press('Make a code')
  fill('Current password', 'wrong')
  await press('Make code')
  expect(text()).toContain('the current password is wrong')
  fill('Current password', 'right')
  await press('Make code')
  expect(text()).toContain(NEW)

  // The code is not lost by closing the dialog by accident.
  const dialog = document.querySelector('dialog')!
  dialog.click()
  dialog.close()
  await settle()
  expect(dialog.open).toBe(true)
  expect(text()).toContain(NEW)
  expect(text()).not.toContain('Close')

  await press('I have saved it')
  expect(document.querySelector('dialog')).toBeNull()
  expect(text()).not.toMatch(/no recovery code yet/i)
})

it('does not bother accounts that have a code, also one made in another browser', async () => {
  saveSession({ token: 't', refresh_token: 'r', user })
  user = { ...user, recovery_code_at: made }
  await open('/')
  expect(text()).not.toMatch(/no recovery code yet/i)
})

it('tells after a password change that the code still works', async () => {
  user.recovery_code_at = made
  saveSession({ token: 't', refresh_token: 'r', user })
  await open('/')
  await press('Account')
  await press('Change password')
  fill('Current password', 'right')
  fill('New password', 'a new password')
  await press('Change password')
  expect(text()).toContain('The password is changed.')
  expect(text()).toMatch(/Your recovery code of .*2026.* still works/)
})
