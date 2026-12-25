<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, errorText } from '@/api'
import DocumentPane from '@/components/DocumentPane.vue'
import ShareDialog from '@/components/ShareDialog.vue'
import Sidebar from '@/components/Sidebar.vue'
import { useRoomStore } from '@/stores/room'
import type { Document, Room } from '@/types'

const props = defineProps<{ roomId: string; documentId?: string }>()

const router = useRouter()
const store = useRoomStore()
const room = ref<Room>()
const documents = ref<Document[]>([])
const error = ref('')
const menu = ref(false)
const share = ref(false)

const canEdit = computed(() => room.value?.role === 'owner' || room.value?.role === 'editor')
const current = computed(() => documents.value.find((d) => d.id === props.documentId))

async function run(action: () => Promise<unknown>) {
  error.value = ''
  try {
    await action()
  } catch (e) {
    error.value = errorText(e)
  }
}

async function load() {
  const id = props.roomId
  const [r, d] = await Promise.all([api.get<Room>(`/rooms/${id}`), api.get<Document[]>(`/rooms/${id}/documents`)])
  if (id !== props.roomId) return // another room was opened meanwhile
  room.value = r.data
  documents.value = d.data
  document.title = `${r.data.name} - Realtime Collab`
}

function open(id: string | undefined) {
  return router.replace(id ? `/rooms/${props.roomId}/${id}` : `/rooms/${props.roomId}`)
}

watch(
  () => props.roomId,
  () => {
    room.value = undefined
    documents.value = []
    share.value = false
    void run(load)
  },
  { immediate: true },
)

// Without a document in the address, or with one that is gone, show the first.
watch([() => props.documentId, documents], () => {
  if (documents.value.length && !current.value) void open(documents.value[0].id)
})

async function addDocument() {
  const title = prompt('Title of the new document')?.trim()
  if (!title) return
  const { data } = await api.post<Document>(`/rooms/${props.roomId}/documents`, { title })
  documents.value = [...documents.value, data]
  await open(data.id)
}

async function renameDocument(doc: Document) {
  const title = prompt('New title', doc.title)?.trim()
  if (!title || title === doc.title) return
  const { data } = await api.put<Document>(`/documents/${doc.id}`, { title })
  documents.value = documents.value.map((d) => (d.id === data.id ? data : d))
}

async function deleteDocument(doc: Document) {
  if (!confirm(`Delete "${doc.title}" with its versions? This cannot be undone.`)) return
  await api.delete(`/documents/${doc.id}`)
  documents.value = documents.value.filter((d) => d.id !== doc.id)
  if (!documents.value.length) await open(undefined)
}

/** The server ended the access: the document, the room or the membership is gone. */
async function denied() {
  await run(load)
  if (!error.value && current.value) error.value = 'You no longer have access to this document. Reload the page to try again.'
  void store.fetchRooms().catch(() => {})
}

async function left() {
  share.value = false
  await store.fetchRooms().catch(() => {})
  await router.push('/')
}
</script>

<template>
  <div class="flex h-dvh">
    <Sidebar v-model:open="menu" />
    <main class="flex-1 min-w-0 flex flex-col">
      <header class="bg-white border-b border-gray-200 px-4 py-2 flex items-center justify-between gap-2">
        <div class="flex items-center gap-2 min-w-0">
          <button class="md:hidden text-sm px-3 py-1.5 rounded border border-gray-300" @click="menu = true">Menu</button>
          <h1 class="font-bold text-gray-900 truncate">{{ room?.name ?? 'Room' }}</h1>
        </div>
        <button v-if="room?.is_member" class="text-sm px-3 py-1.5 rounded border border-gray-300 shrink-0" @click="share = true">
          {{ room.role === 'owner' ? 'Share' : 'Members' }}
        </button>
      </header>

      <div v-if="room" class="flex items-center gap-1 px-4 py-2 bg-gray-50 border-b border-gray-200">
        <select
          :value="documentId"
          class="min-w-0 flex-1 md:flex-none md:w-64 rounded border border-gray-300 bg-white px-2 py-1.5 text-base md:text-sm"
          aria-label="Document"
          @change="open(($event.target as HTMLSelectElement).value)"
        >
          <option v-for="d in documents" :key="d.id" :value="d.id">{{ d.title }}</option>
        </select>
        <template v-if="canEdit">
          <button class="text-sm text-primary-700 hover:underline px-2 py-1.5" @click="run(addDocument)">New</button>
          <template v-if="current">
            <button class="text-sm text-gray-600 hover:underline px-2 py-1.5" @click="run(() => renameDocument(current!))">Rename</button>
            <button class="text-sm text-gray-600 hover:underline px-2 py-1.5" @click="run(() => deleteDocument(current!))">Delete</button>
          </template>
        </template>
      </div>

      <p v-if="error" class="m-4 rounded-lg bg-red-50 px-4 py-2 text-sm text-red-700" role="alert">{{ error }}</p>
      <DocumentPane v-if="room && current" :key="`${current.id} ${canEdit}`" :document="current" :can-edit="canEdit" @denied="denied" />
      <p v-else-if="room && !error" class="p-6 text-sm text-gray-600">This room has no documents.</p>

      <ShareDialog v-if="share && room" :room="room" @close="share = false" @left="left" />
    </main>
  </div>
</template>
