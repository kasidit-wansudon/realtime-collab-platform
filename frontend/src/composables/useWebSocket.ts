import { ref, onUnmounted } from 'vue'
import { WebSocketClient } from '@/websocket/client'
import { useEditorStore } from '@/stores/editor'
import type { WSMessage, PresenceInfo } from '@/types'

export function useWebSocket(roomId: string, userId: string, name: string) {
  const connected = ref(false)
  const error = ref<string | null>(null)
  const editorStore = useEditorStore()

  const wsUrl = `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws`

  const client = new WebSocketClient({
    url: wsUrl,
    roomId,
    userId,
    name,
    onMessage: handleMessage,
    onConnect: () => {
      connected.value = true
      editorStore.setConnected(true)
      error.value = null
    },
    onDisconnect: () => {
      connected.value = false
      editorStore.setConnected(false)
    },
    onError: () => {
      error.value = 'WebSocket connection error'
    },
  })

  function handleMessage(message: WSMessage) {
    switch (message.type) {
      case 'presence':
        editorStore.updateCollaborators(message.payload as PresenceInfo[])
        break
      case 'sync_update':
        // Handle CRDT update via Yjs
        break
      case 'cursor':
        // Handle cursor position update
        break
      case 'error':
        error.value = message.payload as string
        break
    }
  }

  function sendUpdate(data: WSMessage) {
    client.send(data)
  }

  function sendCursorPosition(line: number, column: number) {
    client.send({
      type: 'cursor',
      room_id: roomId,
      payload: { line, column },
    })
  }

  function connect() {
    client.connect()
  }

  function disconnect() {
    client.disconnect()
  }

  onUnmounted(() => {
    client.disconnect()
  })

  return {
    connected,
    error,
    connect,
    disconnect,
    sendUpdate,
    sendCursorPosition,
  }
}
