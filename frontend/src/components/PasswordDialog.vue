<script setup lang="ts">
import { ref } from 'vue'
import { changePassword, errorText } from '@/api'
import { useAuthStore } from '@/stores/auth'
import ModalDialog from './ModalDialog.vue'

const emit = defineEmits<{ close: [] }>()

const auth = useAuthStore()
const current = ref('')
const password = ref('')
const error = ref('')
const loading = ref(false)
const done = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await changePassword(current.value, password.value)
    done.value = true
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <ModalDialog title="Change password" @close="emit('close')">
    <p v-if="done" class="text-sm text-gray-700" role="status">
      The password is changed. You stay signed in here; all other browsers were signed out.
    </p>
    <form v-else class="space-y-3" @submit.prevent="submit">
      <p v-if="error" class="text-sm text-red-600" role="alert">{{ error }}</p>
      <!-- Tells password managers which account this is -->
      <input class="hidden" type="email" autocomplete="username" :value="auth.user?.email" readonly />
      <label class="block text-sm font-medium text-gray-700">
        Current password
        <input v-model="current" type="password" class="input-field mt-1" autocomplete="current-password" required />
      </label>
      <label class="block text-sm font-medium text-gray-700">
        New password
        <input v-model="password" type="password" class="input-field mt-1" autocomplete="new-password" minlength="8" required />
        <span class="block mt-1 text-xs font-normal text-gray-500">At least 8 characters. All other browsers will be signed out.</span>
      </label>
      <div class="flex justify-end pt-2">
        <button class="btn-primary" :disabled="loading">Change password</button>
      </div>
    </form>
  </ModalDialog>
</template>
