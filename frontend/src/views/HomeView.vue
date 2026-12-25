<script setup lang="ts">
import { ref } from 'vue'
import AccountDialog from '@/components/AccountDialog.vue'
import Sidebar from '@/components/Sidebar.vue'
import { useAuthStore } from '@/stores/auth'
import { useRoomStore } from '@/stores/room'

const auth = useAuthStore()
const store = useRoomStore() // filled by the sidebar
const menu = ref(false)
const later = ref(false)
const makingCode = ref(false)
document.title = 'Realtime Collab'
</script>

<template>
  <div class="flex h-dvh">
    <Sidebar v-if="auth.isAuthenticated" v-model:open="menu" />
    <main class="flex-1 min-w-0 flex flex-col">
      <header class="bg-white border-b border-gray-200 px-4 md:px-6 py-3 flex items-center justify-between gap-3">
        <div class="flex items-center gap-3 min-w-0">
          <button v-if="auth.isAuthenticated" class="md:hidden text-sm px-3 py-1.5 rounded border border-gray-300" @click="menu = true">
            Menu
          </button>
          <h1 class="text-xl font-bold text-gray-900 truncate">{{ auth.isAuthenticated ? 'Your rooms' : 'Realtime Collab' }}</h1>
        </div>
        <router-link v-if="!auth.isAuthenticated" to="/login" class="btn-primary shrink-0">Sign in</router-link>
      </header>

      <div class="flex-1 p-4 md:p-6 overflow-y-auto">
        <section v-if="auth.needsCode && !later" class="mb-6 rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm" aria-label="Recovery code">
          <p class="text-gray-800">
            Your account has no recovery code yet. Without one you cannot get back in if you forget your password, because no email is sent.
          </p>
          <div class="mt-3 flex flex-wrap gap-2">
            <button class="btn-primary" @click="makingCode = true">Make a code</button>
            <button class="btn-secondary" @click="later = true">Later</button>
          </div>
        </section>
        <div v-if="!auth.isAuthenticated" class="max-w-3xl mx-auto text-center mt-10 md:mt-20">
          <h2 class="text-3xl md:text-4xl font-bold text-gray-900 mb-4">Write together, at the same time</h2>
          <p class="text-lg text-gray-600 mb-8">Create a room, send a link, and edit Markdown documents together.</p>
          <router-link to="/login" class="btn-primary inline-block text-lg px-8 py-3">Get started</router-link>
          <div class="mt-12 grid gap-4 md:grid-cols-3 text-left">
            <div class="card">
              <h3 class="font-bold text-gray-900 mb-2">Live editing</h3>
              <p class="text-sm text-gray-600">Everyone sees the others' text and cursors while they type.</p>
            </div>
            <div class="card">
              <h3 class="font-bold text-gray-900 mb-2">No conflicts</h3>
              <p class="text-sm text-gray-600">If the connection breaks, keep writing. Changes are merged when it is back.</p>
            </div>
            <div class="card">
              <h3 class="font-bold text-gray-900 mb-2">Versions</h3>
              <p class="text-sm text-gray-600">Save a version when a text is ready and bring it back at any time.</p>
            </div>
          </div>
        </div>

        <p v-else-if="store.loaded && !store.rooms.length" class="text-center mt-20 text-gray-600">
          No rooms yet. Create the first one with "+ New" in the menu.
        </p>

        <div v-else class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          <router-link v-for="room in store.rooms" :key="room.id" :to="`/rooms/${room.id}`" class="card hover:shadow-md transition-shadow">
            <div class="flex items-start justify-between gap-3">
              <h2 class="font-bold text-gray-900 min-w-0 break-words">{{ room.name }}</h2>
              <span
                class="text-xs px-2 py-1 rounded-full shrink-0"
                :class="room.is_public ? 'bg-green-100 text-green-800' : 'bg-gray-100 text-gray-700'"
              >
                {{ room.is_public ? 'Public' : 'Private' }}
              </span>
            </div>
            <p class="text-sm text-gray-600 mt-1">{{ room.description || 'No description' }}</p>
          </router-link>
        </div>
      </div>
    </main>
    <AccountDialog v-if="makingCode" start="code" @close="makingCode = false" />
  </div>
</template>
