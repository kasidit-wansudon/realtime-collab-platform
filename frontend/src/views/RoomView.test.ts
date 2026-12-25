// @vitest-environment happy-dom
import { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, type App } from 'vue'
import { createMemoryHistory, createRouter, type Router, RouterView } from 'vue-router'
import { api } from '@/api'
import type { Document, Room } from '@/types'
import RoomView from './RoomView.vue'

/** What the server knows. Tests change it like a second person would. */
let room: Room | null
let documents: Document[]

const document_ = (id: string, title: string): Document => ({ id, title, room_id: 'r', created_at: '' })

// Stands in for the editor with its WebSocket.
let opened: string[]
let closeSocket: () => void
let setUnsaved: (unsaved: boolean) => void
vi.mock('@/components/Sidebar.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/DocumentPane.vue', () => ({
  default: defineComponent({
    props: { document: { type: Object, required: true }, canEdit: Boolean },
    emits: ['denied', 'unsaved'],
    setup(props, { emit }) {
      opened.push(`${props.document.id} ${props.canEdit ? 'write' : 'read'}`)
      closeSocket = () => emit('denied')
      setUnsaved = (unsaved) => emit('unsaved', unsaved)
      return () => h('div', 'EDITOR')
    },
  }),
}))

const settle = () => new Promise((resolve) => setTimeout(resolve, 10))

async function adapter(config: InternalAxiosRequestConfig): Promise<AxiosResponse> {
  const answer = (data: unknown) => ({ status: 200, data, config, headers: {}, statusText: '' }) as AxiosResponse
  if (config.url === '/rooms') return answer(room ? [room] : [])
  if (!room) {
    const response = { ...answer({ error: 'not found' }), status: 404 }
    throw new AxiosError('refused', undefined, config, null, response)
  }
  if (config.method === 'post') {
    const fresh = document_('n', 'New')
    documents = [...documents, fresh]
    await settle()
    return answer(fresh)
  }
  if (config.method === 'delete') {
    documents = documents.filter((d) => config.url !== `/documents/${d.id}`)
    // The server closes the socket before it answers.
    closeSocket()
    await settle()
    return answer({})
  }
  const now = answer(config.url?.endsWith('/documents') ? documents : { ...room })
  await hold
  return now
}

/** While this is set, answers with lists wait for it, but have what was true before. */
let hold: Promise<void> | undefined

let app: App
let page: HTMLElement
let router: Router
const text = () => page.textContent ?? ''
const buttons = () => [...page.querySelectorAll('button')]

async function open() {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { render: () => 'HOME' } },
      { path: '/rooms/:roomId/:documentId?', component: RoomView, props: true },
    ],
  })
  await router.push('/rooms/r')
  page = document.createElement('div')
  app = createApp(RouterView).use(router).use(createPinia())
  app.mount(page)
  await settle()
}

async function choose(id: string) {
  const list = page.querySelector('select')!
  list.value = id
  list.dispatchEvent(new Event('change'))
  await settle()
}

async function denied() {
  closeSocket()
  await settle()
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
  api.defaults.adapter = adapter
  opened = []
  hold = undefined
  documents = [document_('a', 'First'), document_('b', 'Second')]
  room = {
    id: 'r', name: 'Room', description: '', owner_id: 'o', is_public: false, role: 'editor', is_member: true, created_at: '', updated_at: '',
  }
})
afterEach(() => {
  app.unmount()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('says that the document was deleted by somebody else and shows another one', async () => {
  await open()
  documents = [documents[1]]
  await denied()
  expect(text()).toContain('"First" was deleted.')
  expect(opened).toEqual(['a write', 'b write'])
})

it('does not tell that to the person who deleted it', async () => {
  vi.stubGlobal('confirm', () => true)
  await open()
  buttons().find((b) => b.textContent === 'Delete')!.click()
  await settle()
  expect(text()).not.toContain('was deleted')
  expect(opened).toEqual(['a write', 'b write'])
})

it('closes the editor when the room was deleted or the membership ended', async () => {
  await open()
  room = null
  await denied()
  expect(text()).toContain('This room was deleted, or you are not a member of it.')
  expect(text()).not.toContain('EDITOR')
  expect(buttons().map((b) => b.textContent)).toEqual(['Menu'])
})

it.each(['editor', 'viewer'] as const)('lets a former %s go on reading a public room', async (role) => {
  Object.assign(room!, { is_public: true, role })
  await open()
  Object.assign(room!, { role: 'viewer', is_member: false })
  await denied()
  expect(text()).toContain('EDITOR')
  expect(opened).toEqual([role === 'editor' ? 'a write' : 'a read', 'a read'])
})

it('does not go round in circles when the server refuses again and again', async () => {
  await open()
  for (let i = 0; i < 3; i++) await denied()
  expect(text()).toContain('You no longer have access to this document')
  expect(opened).toHaveLength(2)
})

it('notices changes in a room without documents', async () => {
  documents = []
  await open()
  expect(text()).toContain('This room has no documents.')
  documents = [document_('c', 'Fresh')]
  vi.advanceTimersByTime(5000)
  await settle()
  expect(opened).toEqual(['c write'])
})

it('asks before unsaved changes are lost', async () => {
  const answers = [false, false, true]
  const ask = vi.fn(() => answers.shift())
  vi.stubGlobal('confirm', ask)
  await open()
  setUnsaved(true)

  await choose('b')
  await vi.waitFor(() => expect(ask).toHaveBeenCalledTimes(1), 2000)
  await settle()
  expect(opened).toEqual(['a write'])
  expect(page.querySelector('select')!.value).toBe('a')

  await router.push('/')
  expect(ask).toHaveBeenCalledTimes(2)
  expect(text()).toContain('EDITOR')

  await router.push('/')
  expect(text()).toBe('HOME')
})

it('does not ask when the changes are saved a moment later', async () => {
  const ask = vi.fn(() => false)
  vi.stubGlobal('confirm', ask)
  await open()
  setUnsaved(true)
  await choose('b')
  expect(opened).toEqual(['a write'])
  setUnsaved(false)
  await settle()
  expect(opened).toEqual(['a write', 'b write'])
  expect(ask).not.toHaveBeenCalled()
})

const titles = () => [...page.querySelectorAll('option')].map((o) => o.textContent)

it('shows new and renamed documents of others while one is open', async () => {
  await open()
  documents = [document_('a', 'Renamed'), documents[1], document_('c', 'Fresh')]
  vi.advanceTimersByTime(15_000)
  await settle()
  expect(titles()).toEqual(['Renamed', 'Second', 'Fresh'])

  documents = documents.slice(0, 2)
  window.dispatchEvent(new Event('focus'))
  await settle()
  expect(titles()).toEqual(['Renamed', 'Second'])
  expect(opened, 'the editor stays').toEqual(['a write'])
})

it('says so when the list is the first to know that the document was deleted', async () => {
  await open()
  documents = [documents[1]]
  window.dispatchEvent(new Event('focus'))
  await settle()
  expect(text()).toContain('"First" was deleted.')
  expect(opened).toEqual(['a write', 'b write'])
})

it('keeps an own new document when an older list arrives late', async () => {
  vi.stubGlobal('prompt', () => 'New')
  await open()
  let release = () => {}
  hold = new Promise((resolve) => (release = resolve))
  window.dispatchEvent(new Event('focus'))
  await settle()
  buttons().find((b) => b.textContent === 'New')!.click()
  await settle()
  await settle()
  hold = undefined
  release()
  await settle()
  expect(titles()).toEqual(['First', 'Second', 'New'])
  expect(opened).toEqual(['a write', 'n write'])
})
