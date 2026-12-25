// @vitest-environment happy-dom
import axios, { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'
import { beforeEach, expect, it } from 'vitest'
import { api, changePassword, readSession, renewToken, saveSession } from './api'
import type { Session } from './types'

const user = { id: 'u', email: 'alice@example.com', name: 'Alice', created_at: '', recovery_code_at: null }
const session = (name: string): Session => ({ token: `${name}-access`, refresh_token: `${name}-refresh`, user })

/** Stands in for the server: one valid session, a password change replaces it. */
let valid: string
let answerPasswordChange: () => void

async function adapter(config: InternalAxiosRequestConfig): Promise<AxiosResponse> {
  const answer = (status: number, data: unknown) => {
    const response = { status, data, config, headers: {}, statusText: '' } as AxiosResponse
    if (status < 400) return response
    throw new AxiosError('refused', undefined, config, null, response)
  }
  const body = JSON.parse(String(config.data)) as Record<string, string>
  if (config.url?.endsWith('/auth/refresh')) {
    return body.refresh_token === `${valid}-refresh` ? answer(200, session(valid)) : answer(401, { error: 'expired' })
  }
  if (body.current_password !== 'right') return answer(403, { error: 'the current password is wrong' })
  valid = 'new'
  await new Promise<void>((resolve) => (answerPasswordChange = resolve))
  return answer(200, session('new'))
}

beforeEach(() => {
  api.defaults.adapter = axios.defaults.adapter = adapter
  valid = 'old'
  saveSession(session('old'))
})

const settle = () => new Promise((resolve) => setTimeout(resolve, 20))

it('stays signed in when the old session ends before the new one arrives', async () => {
  const change = changePassword('right', 'a new password')
  await settle()
  const renewed = renewToken() // the WebSocket was closed and asks for a token
  await settle()
  answerPasswordChange()
  await change
  expect(await renewed).toBe('new-access')
  expect(readSession()?.token).toBe('new-access')
})

it('takes over the session when another tab changed the password', async () => {
  valid = 'new'
  const renewed = renewToken()
  localStorage.setItem('session', JSON.stringify(session('new')))
  expect(await renewed).toBe('new-access')
  expect(readSession()?.token).toBe('new-access')
})

it('ends the session when it was ended elsewhere', async () => {
  valid = 'new'
  expect(await renewToken()).toBeNull()
  expect(readSession()).toBeNull()
  await expect(changePassword('right', 'a new password')).rejects.toThrow('sign in again')
})

it('keeps the session when the current password is wrong', async () => {
  await expect(changePassword('wrong', 'a new password')).rejects.toThrow()
  expect(readSession()?.token).toBe('old-access')
})
