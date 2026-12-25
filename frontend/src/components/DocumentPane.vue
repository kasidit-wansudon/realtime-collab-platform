<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { Awareness } from 'y-protocols/awareness'
import * as Y from 'yjs'
import { readSession, renewToken } from '@/api'
import { CollabProvider, type Status } from '@/collab/provider'
import { useAuthStore } from '@/stores/auth'
import type { Document } from '@/types'
import Editor from './Editor.vue'
import HistoryDialog from './HistoryDialog.vue'
import MarkdownPreview from './MarkdownPreview.vue'
import PresenceList, { type Person } from './PresenceList.vue'

// The parent creates a new pane for every document (key), so this runs once.
const props = defineProps<{ document: Document; canEdit: boolean }>()
const emit = defineEmits<{ denied: []; unsaved: [now: boolean] }>()

const COLORS = ['#2563eb', '#15803d', '#b45309', '#7e22ce', '#be185d', '#4338ca', '#b91c1c', '#0f766e']

const auth = useAuthStore()
const doc = new Y.Doc()
const text = doc.getText('content')
const awareness = new Awareness(doc)

const content = ref('')
const status = ref<Status>('connecting')
const wasOnline = ref(false)
const unsaved = ref(false)
/** The last insertion was refused, because the text would be too large. */
const full = ref(false)
const people = shallowRef<Person[]>([])
const preview = ref(window.matchMedia('(min-width: 768px)').matches)
const showHistory = ref(false)

text.observe(() => (content.value = text.toString()))
awareness.on('change', () => {
  people.value = [...awareness.getStates()].flatMap(([id, state]) =>
    state.user ? [{ id, name: String(state.user.name), color: String(state.user.color) }] : [],
  )
})
const color = COLORS[doc.clientID % COLORS.length]
awareness.setLocalStateField('user', { name: auth.user?.name ?? '', color, colorLight: `${color}33` })

const provider = new CollabProvider({
  url: `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws`,
  documentId: props.document.id,
  canEdit: props.canEdit,
  doc,
  awareness,
  getToken: () => readSession()?.token ?? null,
  renewToken,
  onStatus: (s) => {
    status.value = s
    if (s === 'online') wasOnline.value = true
    if (s === 'denied') emit('denied')
  },
  onUnsaved: (u) => {
    unsaved.value = u
    emit('unsaved', u)
  },
})

const statusText = computed(() => {
  if (status.value === 'denied') return 'No access'
  if (status.value === 'too-large') return 'Not saved'
  if (status.value !== 'online') return wasOnline.value ? 'Offline, reconnecting' : 'Connecting'
  if (!props.canEdit) return 'Read only'
  return unsaved.value ? 'Saving' : 'Saved'
})

function restore(saved: string) {
  doc.transact(() => {
    text.delete(0, text.length)
    text.insert(0, saved)
  })
  showHistory.value = false
}

const online = () => provider.reconnect()
const leave = (event: BeforeUnloadEvent) => {
  if (unsaved.value) event.preventDefault()
}
const hide = () => awareness.setLocalState(null)
window.addEventListener('online', online)
window.addEventListener('beforeunload', leave)
window.addEventListener('pagehide', hide)
onBeforeUnmount(() => {
  window.removeEventListener('online', online)
  window.removeEventListener('beforeunload', leave)
  window.removeEventListener('pagehide', hide)
  emit('unsaved', false) // what is not saved by now is gone
  provider.destroy()
  awareness.destroy()
  doc.destroy()
})
</script>

<template>
  <div class="flex-1 min-h-0 flex flex-col">
    <div class="flex items-center justify-between gap-2 px-4 py-2 border-b border-gray-200 bg-white">
      <div class="flex items-center gap-3 min-w-0">
        <span class="flex items-center gap-1.5 text-sm text-gray-600" role="status">
          <span class="w-2 h-2 rounded-full shrink-0" :class="status === 'online' ? 'bg-green-500' : 'bg-red-500'"></span>
          <span class="truncate">{{ statusText }}</span>
        </span>
        <PresenceList :people="people" />
      </div>
      <div class="flex gap-2 shrink-0">
        <button class="text-sm px-3 py-1.5 rounded border border-gray-300 text-gray-700" :disabled="!wasOnline" @click="showHistory = true">
          Versions
        </button>
        <button
          class="text-sm px-3 py-1.5 rounded border"
          :class="preview ? 'border-primary-500 text-primary-700 bg-primary-50' : 'border-gray-300 text-gray-700'"
          :aria-pressed="preview"
          @click="preview = !preview"
        >
          Preview
        </button>
      </div>
    </div>

    <p v-if="status === 'too-large'" class="m-4 rounded-lg bg-red-50 px-4 py-2 text-sm text-red-700" role="alert">
      Your last changes are too large to be saved. Copy what you need and reload the page.
    </p>
    <p v-else-if="full" class="m-4 rounded-lg bg-red-50 px-4 py-2 text-sm text-red-700" role="alert">
      Nothing was inserted: a document can have at most 4 MB of text.
    </p>

    <!-- Computer: side by side. Phone: the preview covers the editor. -->
    <div class="flex-1 min-h-0 flex">
      <div class="flex-1 min-w-0" :class="{ 'hidden md:block': preview }">
        <Editor v-if="wasOnline" :text="text" :awareness="awareness" :read-only="!canEdit" @full="full = $event" />
        <p v-else class="p-6 text-sm text-gray-600">Loading the document.</p>
      </div>
      <div v-if="preview" class="flex-1 min-w-0 md:border-l border-gray-200">
        <MarkdownPreview :content="content" />
      </div>
    </div>

    <HistoryDialog
      v-if="showHistory"
      :document-id="document.id"
      :can-edit="canEdit"
      :current-text="() => text.toString()"
      @restore="restore"
      @close="showHistory = false"
    />
  </div>
</template>
