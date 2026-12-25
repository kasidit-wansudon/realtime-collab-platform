<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'

/** Shows a new code. This is the only time: the server keeps just a hash of it. */
const props = defineProps<{ code: string; email: string }>()
const emit = defineEmits<{ saved: [] }>()

const copied = ref(false)
const error = ref('')

// Reloading the page or going back loses the code, and nothing would tell later that it is missing.
let kept = false
const warn = (e: BeforeUnloadEvent) => {
  if (!kept) e.preventDefault()
}
onMounted(() => window.addEventListener('beforeunload', warn))
onBeforeUnmount(() => window.removeEventListener('beforeunload', warn))
onBeforeRouteLeave(() => kept || window.confirm('This code is only shown now. Leave without saving it?'))

function saved() {
  kept = true
  emit('saved')
}

async function copy() {
  error.value = ''
  try {
    await navigator.clipboard.writeText(props.code)
    copied.value = kept = true
  } catch {
    error.value = 'Copying is blocked by the browser. Select the code and copy it by hand, or download it.'
  }
}

function download() {
  const text = [
    'Recovery code for Realtime Collab',
    '',
    props.code,
    '',
    `Account: ${props.email}`,
    `Use it at: ${window.location.origin}/recover`,
    'It works once. Do not give it to anybody.',
    '',
  ].join('\r\n')
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = 'realtime-collab-recovery-code.txt'
  link.click()
  kept = true
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
</script>

<template>
  <div>
    <p class="select-all whitespace-nowrap rounded-lg bg-gray-100 px-1 py-4 text-center font-mono font-semibold min-[380px]:text-lg" data-testid="code">
      {{ code }}
    </p>
    <p v-if="error" class="mt-2 text-sm text-red-600" role="alert">{{ error }}</p>
    <div class="mt-3 grid grid-cols-2 gap-2">
      <button type="button" class="btn-secondary" @click="copy">{{ copied ? 'Copied' : 'Copy' }}</button>
      <button type="button" class="btn-secondary" @click="download">Download</button>
    </div>
    <p class="mt-4 text-sm text-gray-700">
      With this code you get back in if you forget your password. No email is sent, so there is no other way.
      <strong>It is only shown now</strong> and works once.
    </p>
    <p class="mt-2 text-sm text-gray-600">Keep it where you keep your passwords, or on paper. Whoever has it can open your account.</p>
    <button type="button" class="btn-primary mt-5 w-full" @click="saved">I have saved it</button>
  </div>
</template>
