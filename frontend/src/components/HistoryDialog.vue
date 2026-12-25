<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errorText } from '@/api'
import type { DocumentVersion } from '@/types'
import ModalDialog from './ModalDialog.vue'

const props = defineProps<{ documentId: string; canEdit: boolean; currentText: () => string }>()
const emit = defineEmits<{ close: []; restore: [content: string] }>()

const versions = ref<DocumentVersion[]>([])
const loading = ref(true)
const opened = ref('')
const error = ref('')

async function run(action: () => Promise<unknown>) {
  error.value = ''
  try {
    await action()
  } catch (e) {
    error.value = errorText(e)
  }
}

onMounted(async () => {
  await run(async () => {
    versions.value = (await api.get<DocumentVersion[]>(`/documents/${props.documentId}/versions`)).data
  })
  loading.value = false
})

async function save() {
  const { data } = await api.post<DocumentVersion>(`/documents/${props.documentId}/versions`, { content: props.currentText() })
  versions.value.unshift(data)
}

async function restore(version: DocumentVersion) {
  // Keep the text that gets replaced, unless it is saved already.
  if (props.currentText() !== versions.value[0]?.content) await save()
  emit('restore', version.content)
}
</script>

<template>
  <ModalDialog title="Versions" @close="emit('close')">
    <p v-if="error" class="mb-3 text-sm text-red-600">{{ error }}</p>
    <button v-if="canEdit" class="btn-primary mb-4" @click="run(save)">Save this version</button>
    <p v-if="!loading && !versions.length" class="text-sm text-gray-600">No version has been saved yet.</p>
    <ul class="divide-y divide-gray-100">
      <li v-for="version in versions" :key="version.id" class="py-3 text-sm">
        <div class="flex items-center justify-between gap-3">
          <div>
            <span class="font-medium">Version {{ version.version }}</span>
            <div class="text-gray-500">{{ version.author_name }}, {{ new Date(version.created_at).toLocaleString() }}</div>
          </div>
          <div class="flex gap-3">
            <button class="text-primary-600 hover:underline py-1" @click="opened = opened === version.id ? '' : version.id">
              {{ opened === version.id ? 'Hide' : 'Show' }}
            </button>
            <button v-if="canEdit" class="text-primary-600 hover:underline py-1" @click="run(() => restore(version))">Restore</button>
          </div>
        </div>
        <pre v-if="opened === version.id" class="mt-2 max-h-60 overflow-y-auto whitespace-pre-wrap break-words rounded-lg bg-gray-50 p-3">{{ version.content || '(empty)' }}</pre>
      </li>
    </ul>
  </ModalDialog>
</template>
