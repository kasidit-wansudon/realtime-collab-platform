import * as Y from 'yjs'
import {
  applyAwarenessUpdate,
  encodeAwarenessUpdate,
  modifyAwarenessUpdate,
  removeAwarenessStates,
  type Awareness,
} from 'y-protocols/awareness'

// Kinds of binary messages; the protocol is described in backend/internal/ws/hub.go.
const UPDATE = 0
const AWARENESS = 1
const SNAPSHOT = 2
const SYNC = 2
const STORED = 3
const JOINED = 4

const OPEN = 1 // WebSocket.OPEN

const CLOSE_LOST = 1006
const CLOSE_TOO_LARGE = 1009
const CLOSE_UNAUTHORIZED = 4401
const CLOSE_FORBIDDEN = 4403
const CLOSE_NOT_FOUND = 4404

/** The server is heard every 30 seconds, with a message of kind 5 if there is nothing else. */
const SILENCE = 75_000
/** How long opening a document may take. */
const OPENING = 60_000
/** How long the server may take to confirm a change, and how much longer per byte on a slow line. */
const CONFIRM = 15_000
const CONFIRM_PER_BYTE = 1 / 10

/** The server refuses larger messages (maxMessageSize in hub.go). */
const MAX_MESSAGE = 16 << 20

/** Once a document has this many stored updates, a browser replaces them by one. */
const COMPACT_AFTER = 200

/** too-large: the changes can never be saved, so there is no use in connecting again. */
export type Status = 'connecting' | 'online' | 'offline' | 'denied' | 'too-large'

export interface ProviderOptions {
  url: string
  documentId: string
  canEdit: boolean
  doc: Y.Doc
  awareness: Awareness
  getToken: () => string | null
  /** Returns a new token, or null when the user has to sign in again. */
  renewToken: () => Promise<string | null>
  onStatus?: (status: Status) => void
  /** Called with true while there are changes that the server has not stored. */
  onUnsaved?: (unsaved: boolean) => void
  WebSocketClass?: new (url: string) => WebSocket
}

function withHeader(kind: number, data: Uint8Array, number?: number): Uint8Array<ArrayBuffer> {
  const offset = number === undefined ? 1 : 9
  const message = new Uint8Array(offset + data.length)
  message[0] = kind
  if (number !== undefined) new DataView(message.buffer).setBigUint64(1, BigInt(number))
  message.set(data, offset)
  return message
}

type Json = Record<string, unknown> | null | undefined

const isIndex = (value: unknown) => Number.isSafeInteger(value) && (value as number) >= 0

function cleanPosition(position: Json) {
  const item = position?.item as Json
  if (position?.tname !== 'content' || (item && !(isIndex(item.client) && isIndex(item.clock)))) return null
  return {
    type: null,
    tname: 'content',
    item: item ? { client: item.client, clock: item.clock } : null,
    assoc: Number(position.assoc) < 0 ? -1 : 0,
  }
}

/**
 * The name and cursor of somebody else, reduced to what the page uses. Everybody who may
 * read a document can send anything here, and the editor writes the colours into a style.
 */
function cleanState(state: Json) {
  if (!state) return null
  const user = state.user as Json
  const cursor = state.cursor as Json
  const anchor = cleanPosition(cursor?.anchor as Json)
  const head = cleanPosition(cursor?.head as Json)
  const color = /^#[0-9a-f]{6}$/i.test(String(user?.color)) ? String(user?.color) : '#4b5563'
  return {
    ...(user && { user: { name: String(user.name ?? '').slice(0, 100), color, colorLight: `${color}33` } }),
    cursor: anchor && head ? { anchor, head } : null,
  }
}

/**
 * Keeps a Yjs document in step with the server. Changes made while offline stay in
 * the document and are sent after the next connection.
 */
export class CollabProvider {
  private ws: WebSocket | null = null
  private synced = false
  private unstored = 0
  /** Sizes of the updates that the server has not confirmed yet. */
  private sent: number[] = []
  private confirmTimer: ReturnType<typeof setTimeout> | undefined
  private silenceTimer: ReturnType<typeof setTimeout> | undefined
  private unsaved = false
  private attempts = 0
  private timer: ReturnType<typeof setTimeout> | undefined
  private renewed = false
  private ended = false

  constructor(private readonly options: ProviderOptions) {
    options.doc.on('update', this.onDocUpdate)
    options.awareness.on('update', this.onAwarenessUpdate)
    this.connect()
  }

  /**
   * Connect again now, because the network is back. A connection from before may be dead
   * without the browser knowing it, so it is replaced.
   */
  reconnect() {
    if (this.ended) return
    clearTimeout(this.timer)
    this.attempts = 0
    this.disconnect()
    this.connect()
  }

  destroy() {
    // Tells the others that this cursor is gone, so it has to happen before closing.
    removeAwarenessStates(this.options.awareness, [this.options.doc.clientID], 'local')
    this.ended = true
    clearTimeout(this.timer)
    this.options.doc.off('update', this.onDocUpdate)
    this.options.awareness.off('update', this.onAwarenessUpdate)
    this.disconnect()
  }

  /** Forgets the connection, if there is one. */
  private disconnect() {
    clearTimeout(this.confirmTimer)
    clearTimeout(this.silenceTimer)
    const { ws } = this
    this.ws = null
    this.synced = false
    this.sent = []
    ws?.close()
    const { awareness, doc } = this.options
    const others = [...awareness.getStates().keys()].filter((id) => id !== doc.clientID)
    removeAwarenessStates(awareness, others, this)
    // They will say the same again after the next connection, which must not count as old news.
    others.forEach((id) => awareness.meta.delete(id))
  }

  /** The line is dead although the browser has not noticed. */
  private lost = () => void this.onClose(CLOSE_LOST)

  private expectMessage(within: number) {
    clearTimeout(this.silenceTimer)
    this.silenceTimer = setTimeout(this.lost, within)
  }

  private expectConfirmation() {
    clearTimeout(this.confirmTimer)
    if (!this.sent.length) return
    const bytes = this.sent.reduce((sum, size) => sum + size, 0)
    this.confirmTimer = setTimeout(this.lost, CONFIRM + bytes * CONFIRM_PER_BYTE)
  }

  private connect() {
    this.options.onStatus?.('connecting')
    const ws = new (this.options.WebSocketClass ?? WebSocket)(this.options.url)
    ws.binaryType = 'arraybuffer'
    this.ws = ws
    this.expectMessage(OPENING)
    ws.onopen = () => ws.send(JSON.stringify({ token: this.options.getToken(), document: this.options.documentId }))
    ws.onmessage = (event: MessageEvent) => {
      if (this.ws === ws) this.onMessage(new Uint8Array(event.data as ArrayBuffer))
    }
    ws.onclose = (event: CloseEvent) => {
      if (this.ws === ws) void this.onClose(event.code)
    }
  }

  private async onClose(code: number) {
    this.disconnect()
    if (code === CLOSE_FORBIDDEN || code === CLOSE_NOT_FOUND) return this.stop('denied')
    if (code === CLOSE_TOO_LARGE) return this.stop('too-large')
    this.options.onStatus?.('offline')

    if (code === CLOSE_UNAUTHORIZED && !this.renewed) {
      this.renewed = true
      try {
        if (!(await this.options.renewToken())) return this.stop('denied')
        if (!this.ended && !this.ws) this.connect()
        return
      } catch {
        // The server cannot be reached: try again later like after any lost connection.
        this.renewed = false
      }
    } else if (code === CLOSE_UNAUTHORIZED) {
      return this.stop('denied')
    }
    if (this.ended) return
    const delay = Math.min(30_000, 500 * 2 ** this.attempts++)
    this.timer = setTimeout(() => this.connect(), delay)
  }

  private stop(status: 'denied' | 'too-large') {
    this.ended = true
    this.options.onStatus?.(status)
  }

  private onMessage(message: Uint8Array) {
    const { doc, awareness } = this.options
    this.expectMessage(SILENCE)
    switch (message[0]) {
      case UPDATE:
        Y.applyUpdate(doc, message.subarray(9), this)
        break
      case AWARENESS: {
        const own = awareness.getLocalState()
        applyAwarenessUpdate(awareness, modifyAwarenessUpdate(message.subarray(1), cleanState), this)
        // Nobody else speaks for this browser. Setting it again corrects it for the others too.
        if (awareness.getLocalState() !== own) awareness.setLocalState(own)
        break
      }
      case SYNC:
        this.onSync(message)
        break
      case STORED:
        this.unstored--
        this.sent.shift()
        this.expectConfirmation()
        this.reportUnsaved()
        break
      case JOINED:
        this.sendAwareness([doc.clientID])
        break
    }
  }

  private onSync(message: Uint8Array) {
    const { doc, canEdit } = this.options
    const view = new DataView(message.buffer, message.byteOffset, message.byteLength)
    const last = Number(view.getBigUint64(1))
    const updates: Uint8Array[] = []
    for (let at = 9; at < message.length; ) {
      const length = view.getUint32(at)
      updates.push(message.subarray(at + 4, at + 4 + length))
      at += 4 + length
    }

    doc.transact(() => updates.forEach((update) => Y.applyUpdate(doc, update, this)), this)
    this.synced = true
    this.attempts = 0
    this.renewed = false
    this.unstored = 0
    this.options.onStatus?.('online')
    this.sendAwareness([doc.clientID])

    if (canEdit) {
      // Send what the server does not have: everything typed while offline.
      const stored = new Y.Doc()
      updates.forEach((update) => Y.applyUpdate(stored, update))
      if (!Y.equalSnapshots(Y.snapshot(stored), Y.snapshot(doc))) {
        this.sendUpdate(Y.encodeStateAsUpdate(doc, Y.encodeStateVector(stored)))
      }
      stored.destroy()
      if (updates.length > COMPACT_AFTER) {
        const snapshot = withHeader(SNAPSHOT, Y.encodeStateAsUpdate(doc), last)
        if (snapshot.length <= MAX_MESSAGE) this.ws?.send(snapshot)
      }
    }
    this.reportUnsaved()
  }

  private sendUpdate(update: Uint8Array) {
    this.unstored++
    const message = withHeader(UPDATE, update)
    if (message.length > MAX_MESSAGE) return void this.onClose(CLOSE_TOO_LARGE)
    this.ws?.send(message)
    this.sent.push(update.length)
    if (this.sent.length === 1) this.expectConfirmation()
  }

  private sendAwareness(clients: number[]) {
    if (this.synced && this.ws?.readyState === OPEN) this.ws.send(withHeader(AWARENESS, encodeAwarenessUpdate(this.options.awareness, clients)))
  }

  private onDocUpdate = (update: Uint8Array, origin: unknown) => {
    if (origin === this || !this.options.canEdit) return
    if (this.synced) this.sendUpdate(update)
    else this.unstored++ // sent as one update after the next sync
    this.reportUnsaved()
  }

  private onAwarenessUpdate = (change: { added: number[]; updated: number[]; removed: number[] }, origin: unknown) => {
    if (origin === 'local') this.sendAwareness([...change.added, ...change.updated, ...change.removed])
  }

  private reportUnsaved() {
    const unsaved = this.unstored > 0
    if (unsaved !== this.unsaved) {
      this.unsaved = unsaved
      this.options.onUnsaved?.(unsaved)
    }
  }
}
