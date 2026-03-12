import type { WSMessage } from '@/types'

export type MessageHandler = (message: WSMessage) => void

interface WebSocketClientOptions {
  url: string
  roomId: string
  userId: string
  name: string
  onMessage: MessageHandler
  onConnect?: () => void
  onDisconnect?: () => void
  onError?: (error: Event) => void
  reconnectInterval?: number
  maxReconnectAttempts?: number
}

export class WebSocketClient {
  private ws: WebSocket | null = null
  private options: Required<WebSocketClientOptions>
  private reconnectAttempts = 0
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private isIntentionalClose = false

  constructor(options: WebSocketClientOptions) {
    this.options = {
      reconnectInterval: 1000,
      maxReconnectAttempts: 10,
      onConnect: () => {},
      onDisconnect: () => {},
      onError: () => {},
      ...options,
    }
  }

  connect(): void {
    if (this.ws?.readyState === WebSocket.OPEN) return

    const params = new URLSearchParams({
      room: this.options.roomId,
      user: this.options.userId,
      name: this.options.name,
    })

    this.ws = new WebSocket(`${this.options.url}?${params}`)

    this.ws.onopen = () => {
      this.reconnectAttempts = 0
      this.options.onConnect()
    }

    this.ws.onmessage = (event: MessageEvent) => {
      try {
        const message = JSON.parse(event.data as string) as WSMessage
        this.options.onMessage(message)
      } catch {
        // Handle binary CRDT updates
        this.options.onMessage({
          type: 'sync_update',
          payload: event.data,
        })
      }
    }

    this.ws.onclose = () => {
      this.options.onDisconnect()
      if (!this.isIntentionalClose) {
        this.scheduleReconnect()
      }
    }

    this.ws.onerror = (error: Event) => {
      this.options.onError(error)
    }
  }

  send(message: WSMessage): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(message))
    }
  }

  sendBinary(data: ArrayBuffer): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(data)
    }
  }

  disconnect(): void {
    this.isIntentionalClose = true
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    if (this.ws) {
      this.ws.close()
      this.ws = null
    }
  }

  get isConnected(): boolean {
    return this.ws?.readyState === WebSocket.OPEN
  }

  private scheduleReconnect(): void {
    if (this.reconnectAttempts >= this.options.maxReconnectAttempts) {
      console.error('Max reconnection attempts reached')
      return
    }

    const delay = this.options.reconnectInterval * Math.pow(2, this.reconnectAttempts)
    this.reconnectAttempts++

    console.log(`Reconnecting in ${delay}ms (attempt ${this.reconnectAttempts})`)

    this.reconnectTimer = setTimeout(() => {
      this.connect()
    }, delay)
  }
}
