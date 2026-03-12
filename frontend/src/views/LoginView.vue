<script setup lang="ts">
import { ref } from 'vue'
import { useAuth } from '@/composables/useAuth'

const { login, register, loginWithGoogle } = useAuth()

const isRegister = ref(false)
const email = ref('')
const password = ref('')
const name = ref('')
const error = ref('')
const loading = ref(false)

async function handleSubmit() {
  error.value = ''
  loading.value = true
  try {
    if (isRegister.value) {
      await register(email.value, password.value, name.value)
    } else {
      await login(email.value, password.value)
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Authentication failed'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-gray-50">
    <div class="w-full max-w-md">
      <div class="text-center mb-8">
        <h1 class="text-3xl font-bold text-gray-900">Realtime Collab</h1>
        <p class="text-gray-500 mt-2">{{ isRegister ? 'Create your account' : 'Welcome back' }}</p>
      </div>

      <div class="card">
        <form @submit.prevent="handleSubmit" class="space-y-4">
          <div v-if="error" class="bg-red-50 text-red-600 px-4 py-2 rounded-lg text-sm">
            {{ error }}
          </div>

          <div v-if="isRegister">
            <label class="block text-sm font-medium text-gray-700 mb-1">Name</label>
            <input v-model="name" type="text" class="input-field" placeholder="Your name" required />
          </div>

          <div>
            <label class="block text-sm font-medium text-gray-700 mb-1">Email</label>
            <input v-model="email" type="email" class="input-field" placeholder="you@example.com" required />
          </div>

          <div>
            <label class="block text-sm font-medium text-gray-700 mb-1">Password</label>
            <input v-model="password" type="password" class="input-field" placeholder="Min 8 characters" minlength="8" required />
          </div>

          <button type="submit" class="btn-primary w-full" :disabled="loading">
            {{ loading ? 'Please wait...' : (isRegister ? 'Create Account' : 'Sign In') }}
          </button>
        </form>

        <div class="my-4 flex items-center">
          <div class="flex-1 border-t border-gray-200"></div>
          <span class="px-3 text-xs text-gray-400">OR</span>
          <div class="flex-1 border-t border-gray-200"></div>
        </div>

        <button class="w-full btn-secondary flex items-center justify-center space-x-2" @click="loginWithGoogle">
          <svg class="w-5 h-5" viewBox="0 0 24 24"><path fill="#4285F4" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z"/><path fill="#34A853" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z"/><path fill="#FBBC05" d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z"/><path fill="#EA4335" d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z"/></svg>
          <span>Continue with Google</span>
        </button>

        <p class="mt-4 text-center text-sm text-gray-500">
          {{ isRegister ? 'Already have an account?' : "Don't have an account?" }}
          <button class="text-primary-600 hover:underline ml-1" @click="isRegister = !isRegister">
            {{ isRegister ? 'Sign In' : 'Register' }}
          </button>
        </p>
      </div>
    </div>
  </div>
</template>
