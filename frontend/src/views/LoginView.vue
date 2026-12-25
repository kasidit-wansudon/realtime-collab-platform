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

const isRegister = ref(false)
const email = ref('')
const password = ref('')
const name = ref('')
const code = ref('')
const error = ref('')
const loading = ref(false)
document.title = 'Sign in - Realtime Collab'

const proceed = () => router.push(redirectTarget(route))

async function submit() {
  error.value = ''
  loading.value = true
  try {
    if (isRegister.value) {
      code.value = await auth.register(email.value, password.value, name.value)
    } else {
      await auth.login(email.value, password.value)
      await proceed()
    }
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
      <div v-if="code" class="card">
        <h2 class="text-lg font-bold mb-2">Save your recovery code</h2>
        <p class="mb-4 text-sm text-gray-700" role="status">Your account is ready. Before you start, save this code.</p>
        <RecoveryCode :code="code" :email="email" @saved="proceed" />
      </div>
      <div v-else class="card">
        <h2 class="text-lg font-bold mb-4">{{ isRegister ? 'Create an account' : 'Sign in' }}</h2>
        <form class="space-y-4" @submit.prevent="submit">
          <p v-if="error" class="bg-red-50 text-red-700 px-4 py-2 rounded-lg text-sm" role="alert">{{ error }}</p>
          <label v-if="isRegister" class="block text-sm font-medium text-gray-700">
            Name
            <input v-model="name" type="text" class="input-field mt-1" autocomplete="name" maxlength="100" required />
          </label>
          <label class="block text-sm font-medium text-gray-700">
            Email
            <input v-model="email" type="email" class="input-field mt-1" autocomplete="email" required />
          </label>
          <label class="block text-sm font-medium text-gray-700">
            Password
            <input
              v-model="password"
              type="password"
              class="input-field mt-1"
              :autocomplete="isRegister ? 'new-password' : 'current-password'"
              :minlength="isRegister ? 8 : undefined"
              required
            />
            <span v-if="isRegister" class="block mt-1 text-xs font-normal text-gray-500">At least 8 characters</span>
          </label>
          <button class="btn-primary w-full" :disabled="loading">{{ isRegister ? 'Create account' : 'Sign in' }}</button>
        </form>
        <p v-if="!isRegister" class="mt-4 text-center text-sm">
          <router-link :to="{ name: 'recover', query: route.query }" class="text-primary-700 hover:underline py-1">Forgot your password?</router-link>
        </p>
        <p class="mt-4 text-center text-sm text-gray-600">
          {{ isRegister ? 'Already have an account?' : 'No account yet?' }}
          <button class="text-primary-700 hover:underline ml-1 py-1" @click="isRegister = !isRegister">
            {{ isRegister ? 'Sign in' : 'Create one' }}
          </button>
        </p>
      </div>
    </div>
  </main>
</template>
