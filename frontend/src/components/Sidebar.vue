<script setup lang="ts">
import { ref } from 'vue'
import { useRoom } from '@/composables/useRoom'
import { useAuth } from '@/composables/useAuth'
import UserPresence from './UserPresence.vue'

const { rooms, loading, loadRooms, createRoom } = useRoom()
const { user, logout } = useAuth()

const showCreateModal = ref(false)
const newRoomName = ref('')
const newRoomDesc = ref('')
const newRoomPublic = ref(false)

loadRooms()

async function handleCreateRoom() {
  if (!newRoomName.value) return
  await createRoom(newRoomName.value, newRoomDesc.value, newRoomPublic.value)
  showCreateModal.value = false
  newRoomName.value = ''
  newRoomDesc.value = ''
  newRoomPublic.value = false
}
</script>

<template>
  <aside class="w-64 bg-gray-900 text-white flex flex-col h-full">
    <!-- Header -->
    <div class="p-4 border-b border-gray-700">
      <h1 class="text-lg font-bold">Collab Platform</h1>
      <UserPresence />
    </div>

    <!-- Rooms list -->
    <div class="flex-1 overflow-y-auto p-3">
      <div class="flex items-center justify-between mb-3">
        <span class="text-xs font-semibold text-gray-400 uppercase tracking-wide">Rooms</span>
        <button
          class="text-xs text-primary-400 hover:text-primary-300"
          @click="showCreateModal = true"
        >
          + New
        </button>
      </div>

      <div v-if="loading" class="text-sm text-gray-500">Loading...</div>

      <router-link
        v-for="room in rooms"
        :key="room.id"
        :to="`/editor/${room.id}`"
        class="block px-3 py-2 rounded-lg mb-1 text-sm text-gray-300 hover:bg-gray-800 hover:text-white transition-colors"
        active-class="bg-gray-800 text-white"
      >
        <div class="flex items-center">
          <span class="mr-2">{{ room.is_public ? '🌐' : '🔒' }}</span>
          {{ room.name }}
        </div>
      </router-link>
    </div>

    <!-- User info -->
    <div class="p-3 border-t border-gray-700">
      <div class="flex items-center justify-between">
        <span class="text-sm text-gray-400 truncate">{{ user?.email || 'Guest' }}</span>
        <button class="text-xs text-gray-500 hover:text-gray-300" @click="logout">
          Logout
        </button>
      </div>
    </div>

    <!-- Create Room Modal -->
    <Teleport to="body">
      <div
        v-if="showCreateModal"
        class="fixed inset-0 bg-black/50 flex items-center justify-center z-50"
        @click.self="showCreateModal = false"
      >
        <div class="bg-white rounded-xl p-6 w-96 text-gray-900">
          <h2 class="text-lg font-bold mb-4">Create Room</h2>
          <input
            v-model="newRoomName"
            placeholder="Room name"
            class="input-field mb-3"
            @keydown.enter="handleCreateRoom"
          />
          <input
            v-model="newRoomDesc"
            placeholder="Description (optional)"
            class="input-field mb-3"
          />
          <label class="flex items-center mb-4 text-sm">
            <input v-model="newRoomPublic" type="checkbox" class="mr-2" />
            Public room
          </label>
          <div class="flex justify-end space-x-2">
            <button class="btn-secondary" @click="showCreateModal = false">Cancel</button>
            <button class="btn-primary" @click="handleCreateRoom">Create</button>
          </div>
        </div>
      </div>
    </Teleport>
  </aside>
</template>
