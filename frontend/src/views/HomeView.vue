<script setup lang="ts">
import { onMounted } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useRoom } from '@/composables/useRoom'
import Sidebar from '@/components/Sidebar.vue'

const { isAuthenticated } = useAuth()
const { rooms, loading, loadRooms } = useRoom()

onMounted(async () => {
  if (isAuthenticated.value) {
    await loadRooms()
  }
})
</script>

<template>
  <div class="flex h-screen">
    <Sidebar v-if="isAuthenticated" />
    <main class="flex-1 flex flex-col">
      <!-- Header -->
      <header class="bg-white border-b border-gray-200 px-6 py-4">
        <div class="flex items-center justify-between">
          <h1 class="text-2xl font-bold text-gray-900">Realtime Collab Platform</h1>
          <router-link v-if="!isAuthenticated" to="/login" class="btn-primary">
            Sign In
          </router-link>
        </div>
      </header>

      <!-- Content -->
      <div class="flex-1 p-6 overflow-y-auto">
        <div v-if="!isAuthenticated" class="max-w-2xl mx-auto text-center mt-20">
          <h2 class="text-4xl font-bold text-gray-900 mb-4">
            Collaborate in Real-Time
          </h2>
          <p class="text-lg text-gray-600 mb-8">
            Create rooms, invite teammates, and edit documents together with
            CRDT-powered conflict-free collaboration.
          </p>
          <div class="flex justify-center space-x-4">
            <router-link to="/login" class="btn-primary text-lg px-8 py-3">
              Get Started
            </router-link>
          </div>
          <div class="mt-16 grid grid-cols-3 gap-8 text-left">
            <div class="card">
              <h3 class="font-bold text-gray-900 mb-2">Real-time Editing</h3>
              <p class="text-sm text-gray-600">
                Edit documents simultaneously with your team. Changes sync instantly via WebSocket.
              </p>
            </div>
            <div class="card">
              <h3 class="font-bold text-gray-900 mb-2">CRDT Sync</h3>
              <p class="text-sm text-gray-600">
                Conflict-free replicated data types ensure no data is ever lost, even offline.
              </p>
            </div>
            <div class="card">
              <h3 class="font-bold text-gray-900 mb-2">Markdown Preview</h3>
              <p class="text-sm text-gray-600">
                Write in Markdown with live preview. See your formatting in real-time.
              </p>
            </div>
          </div>
        </div>

        <div v-else-if="loading" class="text-center mt-20 text-gray-500">
          Loading your rooms...
        </div>

        <div v-else-if="rooms.length === 0" class="text-center mt-20">
          <h2 class="text-xl font-bold text-gray-700 mb-2">No rooms yet</h2>
          <p class="text-gray-500">Create your first room to start collaborating.</p>
        </div>

        <div v-else class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          <router-link
            v-for="room in rooms"
            :key="room.id"
            :to="`/editor/${room.id}`"
            class="card hover:shadow-md transition-shadow cursor-pointer"
          >
            <div class="flex items-start justify-between">
              <h3 class="font-bold text-gray-900">{{ room.name }}</h3>
              <span class="text-xs px-2 py-1 rounded-full" :class="room.is_public ? 'bg-green-100 text-green-700' : 'bg-gray-100 text-gray-600'">
                {{ room.is_public ? 'Public' : 'Private' }}
              </span>
            </div>
            <p class="text-sm text-gray-500 mt-1">{{ room.description || 'No description' }}</p>
          </router-link>
        </div>
      </div>
    </main>
  </div>
</template>
