// @vitest-environment happy-dom
import type { AxiosResponse } from 'axios'
import { createPinia } from 'pinia'
import { afterEach, expect, it } from 'vitest'
import { createApp, type App } from 'vue'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { api, readSession, saveSession } from '@/api'
import appRouter from '@/router'
import Sidebar from './Sidebar.vue'

let app: App
afterEach(() => {
  app.unmount()
  saveSession(null)
})

it('signs out only when the page may be left', async () => {
  const user = { id: 'u', email: 'a@example.com', name: 'Alice', created_at: '', recovery_code_at: '2026-12-25T10:00:00Z' }
  saveSession({ token: 't', refresh_token: 'r', user })
  api.defaults.adapter = async (config) =>
    ({ status: 200, data: config.url === '/me' ? user : [], config, headers: {}, statusText: '' }) as unknown as AxiosResponse

  let mayLeave = false
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: Sidebar },
      { path: '/login', component: { render: () => 'LOGIN' } },
    ],
  })
  await router.push('/')
  router.beforeEach(() => mayLeave)
  const page = document.createElement('div')
  app = createApp(RouterView).use(router).use(createPinia())
  app.mount(page)
  const signOut = async () => {
    ;[...page.querySelectorAll('button')].find((b) => b.textContent === 'Sign out')!.click()
    await new Promise((resolve) => setTimeout(resolve, 10))
  }

  await signOut()
  expect(readSession()).not.toBeNull()
  mayLeave = true
  await signOut()
  expect(readSession()).toBeNull()
  expect(page.textContent).toBe('LOGIN')
})

it('has the sign-in page at hand, so that signing out works without a connection', () => {
  // A page that still has to be loaded is a function.
  expect(typeof appRouter.resolve('/login').matched[0].components!.default).toBe('object')
})
