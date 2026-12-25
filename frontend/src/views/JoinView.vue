<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { AxiosError } from 'axios'
import { api, errorText } from '@/api'
import type { Room } from '@/types'

const route = useRoute()
const router = useRouter()
const error = ref('')

onMounted(async () => {
  try {
    const { data } = await api.post<Room>(`/invites/${encodeURIComponent(String(route.params.token))}/accept`)
    await router.replace(`/rooms/${data.id}`)
  } catch (e) {
    const gone = e instanceof AxiosError && e.response?.status === 404
    error.value = gone ? 'This invitation has expired or does not exist. Ask for a new link.' : errorText(e)
  }
})
</script>

<template>
  <main class="min-h-dvh flex flex-col items-center justify-center p-6 text-center">
    <template v-if="error">
      <p class="text-gray-800 mb-4">{{ error }}</p>
      <router-link to="/" class="btn-primary">To my rooms</router-link>
    </template>
    <p v-else class="text-gray-600">Joining the room.</p>
  </main>
</template>
