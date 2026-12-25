<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { errorText, refreshUser } from '@/api'
import { useAuthStore } from '@/stores/auth'
import { useRoomStore } from '@/stores/room'
import AccountDialog from './AccountDialog.vue'
import ModalDialog from './ModalDialog.vue'

const open = defineModel<boolean>('open', { default: false })

const auth = useAuthStore()
const store = useRoomStore()
const router = useRouter()

const creating = ref(false)
const account = ref(false)
const name = ref('')
const description = ref('')
const isPublic = ref(false)
const error = ref('')

onMounted(async () => {
  void refreshUser().catch(() => {})
  try {
    await store.fetchRooms()
  } catch (e) {
    error.value = errorText(e)
  }
})

function startCreating() {
  name.value = description.value = error.value = ''
  isPublic.value = false
  creating.value = true
}

async function createRoom() {
  if (!name.value.trim()) return
  try {
    const room = await store.createRoom(name.value.trim(), description.value.trim(), isPublic.value)
    creating.value = open.value = false
    await router.push(`/rooms/${room.id}`)
  } catch (e) {
    error.value = errorText(e)
  }
}

async function logout() {
  // First leave the page: it may ask because of unsaved text, and "Cancel" keeps the session.
  if (await router.push('/login')) return
  auth.logout()
}
</script>

<template>
  <div v-if="open" class="fixed inset-0 z-30 bg-black/50 md:hidden" @click="open = false"></div>
  <aside
    class="fixed inset-y-0 left-0 z-40 w-64 shrink-0 bg-gray-900 text-white flex flex-col transition-transform md:static md:visible md:translate-x-0"
    :class="open ? 'visible' : 'invisible -translate-x-full'"
  >
    <div class="p-4 border-b border-gray-700">
      <router-link to="/" class="text-lg font-bold" @click="open = false">Realtime Collab</router-link>
    </div>

    <nav class="flex-1 overflow-y-auto p-3">
      <div class="flex items-center justify-between mb-2">
        <span class="text-xs font-semibold text-gray-400 uppercase tracking-wide">Rooms</span>
        <button class="text-sm text-primary-300 hover:text-primary-200 px-2 py-1" @click="startCreating">+ New</button>
      </div>
      <p v-if="error && !creating" class="text-sm text-red-300">{{ error }}</p>
      <router-link
        v-for="room in store.rooms"
        :key="room.id"
        :to="`/rooms/${room.id}`"
        class="flex items-center justify-between gap-2 px-3 py-2 rounded-lg mb-1 text-sm text-gray-300 hover:bg-gray-800 hover:text-white transition-colors"
        :class="{ 'bg-gray-800 text-white': $route.params.roomId === room.id }"
        @click="open = false"
      >
        <span class="truncate">{{ room.name }}</span>
        <span v-if="room.is_public" class="text-xs text-gray-400">public</span>
      </router-link>
    </nav>

    <div class="p-3 border-t border-gray-700">
      <div class="px-2 text-sm text-gray-300 truncate" :title="auth.user?.email">{{ auth.user?.name }}</div>
      <div v-if="auth.needsCode" class="px-2 text-sm text-amber-300">No recovery code yet</div>
      <div class="flex items-center justify-between gap-2">
        <button class="text-sm text-gray-400 hover:text-gray-200 px-2 py-1" @click="account = true">Account</button>
        <button class="text-sm text-gray-400 hover:text-gray-200 px-2 py-1" @click="logout">Sign out</button>
      </div>
    </div>
  </aside>

  <AccountDialog v-if="account" @close="account = false" />
  <ModalDialog v-if="creating" title="New room" @close="creating = false">
    <form class="space-y-3" @submit.prevent="createRoom">
      <p v-if="error" class="text-sm text-red-600">{{ error }}</p>
      <label class="block text-sm font-medium text-gray-700">
        Name
        <input v-model="name" class="input-field mt-1" maxlength="100" required />
      </label>
      <label class="block text-sm font-medium text-gray-700">
        Description (optional)
        <input v-model="description" class="input-field mt-1" maxlength="1000" />
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input v-model="isPublic" type="checkbox" />
        Public: everyone with an account can read it
      </label>
      <div class="flex justify-end pt-2">
        <button class="btn-primary">Create room</button>
      </div>
    </form>
  </ModalDialog>
</template>
