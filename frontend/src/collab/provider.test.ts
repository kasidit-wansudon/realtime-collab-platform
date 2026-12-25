import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Awareness, encodeAwarenessUpdate } from 'y-protocols/awareness'
import * as Y from 'yjs'
import { CollabProvider, type ProviderOptions, type Status } from './provider'

/** Stands in for the Go server: keeps updates and relays messages like ws.Hub. */
class FakeServer {
  updates: { seq: number; data: Uint8Array }[] = []
  sockets = new Set<FakeSocket>()
  tokens = new Set(['good'])
  up = true
  private seq = 0

  receive(from: FakeSocket, data: string | Uint8Array) {
    if (typeof data === 'string') {
      const { token } = JSON.parse(data) as { token: string }
      if (!this.tokens.has(token)) return from.drop(4401)
      const parts = this.updates.map(({ data }) => {
        const part = new Uint8Array(4 + data.length)
        new DataView(part.buffer).setUint32(0, data.length)
        part.set(data, 4)
        return part
      })
      from.deliver(this.message(2, this.updates.at(-1)?.seq ?? 0, ...parts))
      this.sockets.forEach((s) => s.deliver(new Uint8Array([4])))
      this.sockets.add(from)
      return
    }
    const others = [...this.sockets].filter((s) => s !== from)
    if (data[0] === 1) others.forEach((s) => s.deliver(data.slice()))
    if (data[0] === 0) {
      const update = data.slice(1)
      this.updates.push({ seq: ++this.seq, data: update })
      from.deliver(this.message(3, this.seq))
      others.forEach((s) => s.deliver(this.message(0, this.seq, update)))
    }
    if (data[0] === 2) {
      const upTo = Number(new DataView(data.buffer).getBigUint64(1))
      this.updates = [{ seq: upTo, data: data.slice(9) }, ...this.updates.filter((u) => u.seq > upTo)]
    }
  }

  private message(kind: number, seq: number, ...parts: Uint8Array[]) {
    const head = new Uint8Array(9)
    head[0] = kind
    new DataView(head.buffer).setBigUint64(1, BigInt(seq))
    return new Uint8Array([head, ...parts].flatMap((p) => [...p]))
  }

  text() {
    const doc = new Y.Doc()
    this.updates.forEach((u) => Y.applyUpdate(doc, u.data))
    return doc.getText('content').toString()
  }
}

let server: FakeServer

class FakeSocket {
  binaryType = ''
  onopen?: () => void
  onmessage?: (e: { data: ArrayBuffer }) => void
  onclose?: (e: { code: number }) => void
  private open = false
  private closed = false
  /** The line is dead, but neither side has noticed. */
  dead = false
  get readyState() {
    return this.open ? 1 : 3
  }

  constructor() {
    setTimeout(() => {
      if (this.closed) return
      if (!server.up) return this.drop(1006)
      this.open = true
      this.onopen?.()
    })
  }
  send(data: string | Uint8Array) {
    if (this.open && !this.dead) server.receive(this, data)
  }
  deliver(data: Uint8Array) {
    setTimeout(() => this.open && !this.dead && this.onmessage?.({ data: data.slice().buffer as ArrayBuffer }))
  }
  drop(code: number) {
    this.open = false
    this.closed = true
    server.sockets.delete(this)
    setTimeout(() => this.onclose?.({ code }))
  }
  close() {
    this.drop(1000)
  }
}

function browser(extra: Partial<ProviderOptions> = {}) {
  const doc = new Y.Doc()
  const awareness = new Awareness(doc)
  const text = doc.getText('content')
  const seen: { status: Status; unsaved: boolean } = { status: 'connecting', unsaved: false }
  const provider = new CollabProvider({
    url: 'ws://test/ws',
    documentId: 'd',
    canEdit: true,
    doc,
    awareness,
    getToken: () => 'good',
    renewToken: async () => 'good',
    onStatus: (s) => (seen.status = s),
    onUnsaved: (u) => (seen.unsaved = u),
    WebSocketClass: FakeSocket as unknown as new (url: string) => WebSocket,
    ...extra,
  })
  return { doc, awareness, text, provider, seen }
}

const settle = (ms = 50) => vi.advanceTimersByTimeAsync(ms)

function cutNetwork() {
  server.up = false
  server.sockets.forEach((s) => s.drop(1006))
}

describe('CollabProvider', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    server = new FakeServer()
  })
  afterEach(() => vi.useRealTimers())

  it('shows edits in the other browser and gives them to later ones', async () => {
    const a = browser()
    const b = browser()
    await settle()
    a.text.insert(0, 'hello')
    expect(a.seen.unsaved).toBe(true)
    await settle()
    expect(a.seen).toEqual({ status: 'online', unsaved: false })
    expect(b.text.toString()).toBe('hello')
    const c = browser()
    await settle()
    expect(c.text.toString()).toBe('hello')
  })

  it('merges edits made offline on both sides', async () => {
    const a = browser()
    const b = browser()
    await settle()
    a.text.insert(0, 'one two three')
    await settle()

    cutNetwork()
    await settle()
    expect(a.seen.status).toBe('offline')
    a.text.insert(0, 'A ')
    a.text.insert(2, '! ')
    b.text.delete(3, 4) // "one three"
    expect(b.seen.unsaved).toBe(true)

    server.up = true
    a.provider.reconnect()
    b.provider.reconnect()
    await settle(1000)
    expect(a.text.toString()).toBe('A ! one three')
    expect(b.text.toString()).toBe('A ! one three')
    expect(server.text()).toBe('A ! one three')
    expect([a.seen.unsaved, b.seen.unsaved]).toEqual([false, false])
  })

  it('connects again when the line has died without a word', async () => {
    const a = browser() // writes, so it misses the answer
    const b = browser() // only reads
    await settle()
    server.sockets.forEach((s) => (s.dead = true))
    a.text.insert(0, 'hello')
    await settle(10_000)
    expect(a.seen.unsaved).toBe(true)
    await settle(10_000)
    expect(a.seen).toEqual({ status: 'online', unsaved: false })
    expect(server.text()).toBe('hello')
    expect(b.text.toString()).toBe('')
    await settle(60_000)
    expect(b.text.toString()).toBe('hello')
  })

  it('replaces the connection when the browser reports that the network is back', async () => {
    const a = browser()
    await settle()
    server.sockets.forEach((s) => (s.dead = true))
    a.text.insert(0, 'hello')
    a.provider.reconnect()
    await settle()
    expect(a.seen).toEqual({ status: 'online', unsaved: false })
    expect(server.text()).toBe('hello')
  })

  it('keeps a quiet connection and gives a large change on a slow line its time', async () => {
    const a = browser()
    await settle()
    const [first] = server.sockets
    for (let i = 0; i < 10; i++) {
      await settle(30_000)
      first.deliver(new Uint8Array([5]))
    }
    const receive = vi.spyOn(server, 'receive').mockImplementation(() => {})
    a.text.insert(0, 'x'.repeat(500_000))
    await settle(50_000)
    receive.mockRestore()
    expect(a.seen).toEqual({ status: 'online', unsaved: true })
    expect([...server.sockets]).toEqual([first])
  })

  it('sends nothing when there is nothing new', async () => {
    const a = browser()
    await settle()
    a.text.insert(0, 'x')
    a.text.delete(0, 1)
    await settle()
    const stored = server.updates.length
    cutNetwork()
    server.up = true
    await settle(5000)
    expect(a.seen.status).toBe('online')
    expect(server.updates).toHaveLength(stored)
  })

  it('compacts a long list of updates without changing the text', async () => {
    const a = browser()
    await settle()
    for (let i = 0; i < 250; i++) a.text.insert(a.text.length, String(i % 10))
    await settle()
    expect(server.updates).toHaveLength(250)
    browser()
    await settle()
    expect(server.updates).toHaveLength(1)
    expect(server.text()).toBe(a.text.toString())
  })

  it('shows who is there and forgets those who leave', async () => {
    const a = browser()
    const b = browser()
    a.awareness.setLocalStateField('user', { name: 'Alice' })
    b.awareness.setLocalStateField('user', { name: 'Bob' })
    await settle()
    const names = () => [...a.awareness.getStates().values()].map((s) => (s.user as { name: string }).name).sort()
    expect(names()).toEqual(['Alice', 'Bob'])
    b.provider.destroy()
    await settle()
    expect(names()).toEqual(['Alice'])
  })

  it('shows the others at once after a new connection', async () => {
    const a = browser()
    const b = browser()
    a.awareness.setLocalStateField('user', { name: 'Alice' })
    await settle()
    b.provider.reconnect()
    expect(b.awareness.getStates().has(a.doc.clientID)).toBe(false)
    await settle(1000)
    expect(b.awareness.getStates().get(a.doc.clientID)?.user).toMatchObject({ name: 'Alice' })
  })

  it('does not trust what others say about themselves', async () => {
    const a = browser()
    const b = browser()
    const color = '#2563eb'
    a.awareness.setLocalStateField('user', { name: 'Alice', color, colorLight: `${color}33` })
    a.text.insert(0, 'hello')
    await settle()

    const at = (index: number) => JSON.parse(JSON.stringify(Y.createRelativePositionFromTypeIndex(b.text, index))) as object
    const good = { user: { name: 'Bob', color, colorLight: `${color}33` }, cursor: { anchor: at(1), head: at(5) } }
    b.awareness.setLocalState(good)
    await settle()
    const seen = () => a.awareness.getStates().get(b.doc.clientID)
    expect(seen()).toEqual(good)

    const css = 'red;position:fixed;inset:0;background-image:url(http://elsewhere/)'
    b.awareness.setLocalState({
      user: { name: 'x'.repeat(5000), color: css, colorLight: css },
      cursor: { anchor: { ...at(1), item: { client: a.doc.clientID, clock: -1 } }, head: at(5) },
      more: 'x'.repeat(5000),
    })
    await settle()
    expect(seen()).toEqual({ user: { name: 'x'.repeat(100), color: '#4b5563', colorLight: '#4b556333' }, cursor: null })

    // Bob claims to be Alice.
    const forged = new Awareness(new Y.Doc())
    forged.states.set(a.doc.clientID, { user: { name: 'Eve' } })
    forged.meta.set(a.doc.clientID, { clock: 100, lastUpdated: 0 })
    const update = encodeAwarenessUpdate(forged, [a.doc.clientID])
    server.sockets.forEach((s) => s.deliver(new Uint8Array([1, ...update])))
    await settle()
    for (const { awareness } of [a, b]) {
      expect(awareness.getStates().get(a.doc.clientID)?.user).toEqual({ name: 'Alice', color, colorLight: `${color}33` })
    }
    forged.destroy()
  })

  it('renews an expired token once and gives up when that fails', async () => {
    let token = 'old'
    const a = browser({ getToken: () => token, renewToken: async () => (token = 'good') })
    await settle()
    expect(a.seen.status).toBe('online')

    const b = browser({ getToken: () => 'old', renewToken: async () => null })
    const c = browser({ getToken: () => 'old', renewToken: async () => 'old' })
    await settle(5000)
    expect(b.seen.status).toBe('denied')
    expect(c.seen.status).toBe('denied')
  })

  it('stops when a change is too large for the server', async () => {
    const a = browser()
    const b = browser()
    await settle()
    a.text.insert(0, 'x'.repeat(17 << 20))
    a.text.insert(0, 'more')
    await settle(120_000)
    expect(a.seen).toEqual({ status: 'too-large', unsaved: true })
    expect(server.updates).toHaveLength(0)
    expect(server.sockets.size).toBe(1)

    // The server may have a lower limit.
    server.sockets.forEach((s) => s.drop(1009))
    await settle(60_000)
    expect(b.seen.status).toBe('too-large')
    expect(server.sockets.size).toBe(0)
  })

  it('stops when access ended', async () => {
    const a = browser()
    await settle()
    server.sockets.forEach((s) => s.drop(4404))
    await settle(60_000)
    expect(a.seen.status).toBe('denied')
    expect(server.sockets.size).toBe(0)
  })
})
