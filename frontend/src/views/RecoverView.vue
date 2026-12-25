<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { errorText } from '@/api'
import RecoveryCode from '@/components/RecoveryCode.vue'
import { redirectTarget } from '@/router/redirect'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

const email = ref('')
const code = ref('')
const password = ref('')
const next = ref('')
const error = ref('')
const loading = ref(false)
document.title = 'Forgot password - Realtime Collab'

async function submit() {
  error.value = ''
  loading.value = true
  try {
    next.value = await auth.recover(email.value, code.value, password.value)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="min-h-dvh flex items-center justify-center p-4">
    <div class="w-full max-w-md">
      <h1 class="text-3xl font-bold text-gray-900 text-center mb-8">Realtime Collab</h1>
      <div v-if="next" class="card">
        <h2 class="text-lg font-bold mb-2">You are back in</h2>
        <p class="mb-4 text-sm text-gray-700" role="status">
          Your new password works, and all other browsers were signed out. The code you used is worth nothing now. This is the next one:
        </p>
        <RecoveryCode :code="next" :email="email" @saved="router.push(redirectTarget(route))" />
      </div>
      <div v-else class="card">
        <h2 class="text-lg font-bold mb-2">Forgot your password?</h2>
        <p class="mb-4 text-sm text-gray-700">Enter the recovery code you got when you created the account, and choose a new password.</p>
        <form class="space-y-4" @submit.prevent="submit">
          <p v-if="error" class="bg-red-50 text-red-700 px-4 py-2 rounded-lg text-sm" role="alert">{{ error }}</p>
          <label class="block text-sm font-medium text-gray-700">
            Email
            <input v-model="email" type="email" class="input-field mt-1" autocomplete="username" required />
          </label>
          <label class="block text-sm font-medium text-gray-700">
            Recovery code
            <input
              v-model="code"
              type="text"
              class="input-field mt-1 font-mono"
              autocomplete="off"
              autocapitalize="characters"
              spellcheck="false"
              maxlength="100"
              required
            />
            <span class="block mt-1 text-xs font-normal text-gray-500">20 letters and numbers. Dashes and capitals do not matter.</span>
          </label>
          <label class="block text-sm font-medium text-gray-700">
            New password
            <input v-model="password" type="password" class="input-field mt-1" autocomplete="new-password" minlength="8" required />
            <span class="block mt-1 text-xs font-normal text-gray-500">At least 8 characters. All other browsers will be signed out.</span>
          </label>
          <button class="btn-primary w-full" :disabled="loading">Set password and sign in</button>
        </form>
        <p class="mt-4 text-sm text-gray-600">
          No code? Then the account cannot be opened, because no email is sent. If a browser is still signed in, do not sign out there: your
          documents can still be read and copied in it.
        </p>
        <p class="mt-4 text-center text-sm">
          <router-link :to="{ name: 'login', query: route.query }" class="text-primary-700 hover:underline py-1">Back to sign in</router-link>
        </p>
      </div>
    </div>
  </main>
</template>
