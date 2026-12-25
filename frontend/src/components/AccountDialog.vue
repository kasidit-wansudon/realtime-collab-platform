<script setup lang="ts">
import { ref } from 'vue'
import { changePassword, errorText, makeRecoveryCode } from '@/api'
import { useAuthStore } from '@/stores/auth'
import ModalDialog from './ModalDialog.vue'
import RecoveryCode from './RecoveryCode.vue'

type Form = 'password' | 'code'

/** Both forms ask for the current password: an open session is not enough. */
const props = defineProps<{ start?: Form }>()
const emit = defineEmits<{ close: [] }>()

const auth = useAuthStore()
const form = ref<Form | ''>(props.start ?? '')
const current = ref('')
const password = ref('')
const code = ref('')
const error = ref('')
const loading = ref(false)
const changed = ref(false)

const date = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })

function show(what: Form | '') {
  form.value = what
  current.value = password.value = error.value = ''
  changed.value = false
}

async function submit(action: () => Promise<void>) {
  error.value = ''
  loading.value = true
  try {
    await action()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}

const submitPassword = () =>
  submit(async () => {
    await changePassword(current.value, password.value)
    show('')
    changed.value = true
  })

const submitCode = () =>
  submit(async () => {
    code.value = await makeRecoveryCode(current.value)
    show('')
  })
</script>

<template>
  <!-- A code that is closed by accident is lost, and the one before no longer works. -->
  <ModalDialog :title="code ? 'Your new recovery code' : 'Account'" :locked="!!code" @close="emit('close')">
    <RecoveryCode v-if="code && auth.user" :code="code" :email="auth.user.email" @saved="emit('close')" />
    <div v-else class="space-y-6">
      <p class="text-sm text-gray-600 break-words">{{ auth.user?.name }}, {{ auth.user?.email }}</p>

      <section>
        <h3 class="text-sm font-semibold text-gray-700 mb-2">Password</h3>
        <p v-if="changed" class="mb-3 rounded-lg bg-primary-50 px-4 py-2 text-sm text-primary-900" role="status">
          The password is changed. You stay signed in here; all other browsers were signed out.
          <template v-if="auth.user?.recovery_code_at">
            Your recovery code of {{ date(auth.user.recovery_code_at) }} still works. Make a new one if somebody else may have it, or if you did
            not make it.
          </template>
        </p>
        <button v-if="form !== 'password'" class="btn-secondary text-sm" @click="show('password')">Change password</button>
        <form v-else class="space-y-3" @submit.prevent="submitPassword">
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
          <div class="flex justify-end gap-2 pt-2">
            <button type="button" class="btn-secondary" @click="show('')">Cancel</button>
            <button class="btn-primary" :disabled="loading">Change password</button>
          </div>
        </form>
      </section>

      <section>
        <h3 class="text-sm font-semibold text-gray-700 mb-2">Recovery code</h3>
        <p v-if="auth.user?.recovery_code_at" class="mb-3 text-sm text-gray-600">
          It lets you back in if you forget your password. Yours was made on {{ date(auth.user.recovery_code_at) }}. If you lost it, or somebody
          else saw it, make a new one: the old one stops working.
        </p>
        <p v-else class="mb-3 text-sm text-gray-600">
          You have none yet. Without one you cannot get back in if you forget your password, because no email is sent.
        </p>
        <button v-if="form !== 'code'" class="btn-secondary text-sm" @click="show('code')">
          {{ auth.user?.recovery_code_at ? 'Make a new code' : 'Make a code' }}
        </button>
        <form v-else class="space-y-3" @submit.prevent="submitCode">
          <p v-if="error" class="text-sm text-red-600" role="alert">{{ error }}</p>
          <input class="hidden" type="email" autocomplete="username" :value="auth.user?.email" readonly />
          <label class="block text-sm font-medium text-gray-700">
            Current password
            <input v-model="current" type="password" class="input-field mt-1" autocomplete="current-password" required />
          </label>
          <div class="flex justify-end gap-2 pt-2">
            <button type="button" class="btn-secondary" @click="show('')">Cancel</button>
            <button class="btn-primary" :disabled="loading">Make code</button>
          </div>
        </form>
      </section>
    </div>
  </ModalDialog>
</template>
