<script setup lang="ts">
import { watch } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useRoomStore } from '@/stores/room'

const auth = useAuthStore()
const rooms = useRoomStore()
const router = useRouter()
const route = useRoute()

// Also covers a session that ended because its tokens expired.
watch(
  () => auth.isAuthenticated,
  (signedIn) => {
    if (signedIn) return
    rooms.reset()
    if (route.meta.requiresAuth) void router.push({ name: 'login', query: { redirect: route.fullPath } })
  },
)
</script>

<template>
  <div class="min-h-dvh bg-gray-50">
    <RouterView />
  </div>
</template>
