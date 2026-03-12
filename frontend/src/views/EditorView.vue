<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useWebSocket } from '@/composables/useWebSocket'
import { useRoom } from '@/composables/useRoom'
import { useEditorStore } from '@/stores/editor'
import { useAuthStore } from '@/stores/auth'
import Editor from '@/components/Editor.vue'
import MarkdownPreview from '@/components/MarkdownPreview.vue'
import Sidebar from '@/components/Sidebar.vue'
import UserPresence from '@/components/UserPresence.vue'

const route = useRoute()
const roomId = route.params.roomId as string
const authStore = useAuthStore()
const editorStore = useEditorStore()
const { loadRoom, currentRoom } = useRoom()
const showPreview = ref(true)

const { connected, connect } = useWebSocket(
  roomId,
  authStore.user?.id || 'anonymous',
  authStore.user?.name || 'Anonymous',
)

onMounted(async () => {
  await loadRoom(roomId)
  if (currentRoom.value) {
    editorStore.setTitle(currentRoom.value.name)
  }
  connect()
})
</script>

<template>
  <div class="flex h-screen">
    <Sidebar />
    <div class="flex-1 flex flex-col">
      <!-- Toolbar -->
      <header class="bg-white border-b border-gray-200 px-4 py-2 flex items-center justify-between">
        <div class="flex items-center space-x-4">
          <h2 class="font-bold text-gray-900">{{ currentRoom?.name || 'Loading...' }}</h2>
          <span
            class="text-xs px-2 py-1 rounded-full"
            :class="connected ? 'bg-green-100 text-green-700' : 'bg-red-100 text-red-700'"
          >
            {{ connected ? 'Connected' : 'Reconnecting...' }}
          </span>
        </div>
        <div class="flex items-center space-x-4">
          <UserPresence />
          <button
            class="text-sm px-3 py-1 rounded border"
            :class="showPreview ? 'border-primary-500 text-primary-600 bg-primary-50' : 'border-gray-300 text-gray-600'"
            @click="showPreview = !showPreview"
          >
            {{ showPreview ? 'Hide Preview' : 'Show Preview' }}
          </button>
        </div>
      </header>

      <!-- Editor + Preview -->
      <div class="flex-1 flex overflow-hidden">
        <div :class="showPreview ? 'w-1/2' : 'w-full'" class="border-r border-gray-200">
          <Editor />
        </div>
        <div v-if="showPreview" class="w-1/2 bg-white">
          <MarkdownPreview />
        </div>
      </div>
    </div>
  </div>
</template>
