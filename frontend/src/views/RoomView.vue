<script setup lang="ts">
import { AxiosError } from 'axios'
import { computed, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRouter } from 'vue-router'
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
const notice = ref('')
/** The room was deleted, or the user is no longer a member. */
const gone = ref(false)
const menu = ref(false)
const share = ref(false)

// What this page ends itself is no news for its user.
const leaving = ref(false)
const deletedHere = new Set<string>()
/** Counts changes to the list made here. A list that was asked for before one is out of date. */
let changes = 0

/** Counts how often the open document was opened again after the server closed it. */
const reopened = ref(0)
let reopenedAt = 0

/** The open document has changes that the server has not stored. Only the pane holds them. */
const unsaved = ref(false)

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

async function load(): Promise<void> {
  const id = props.roomId
  const before = changes
  let answers
  try {
    answers = await Promise.all([api.get<Room>(`/rooms/${id}`), api.get<Document[]>(`/rooms/${id}/documents`)])
  } catch (e) {
    if (id !== props.roomId) return
    if (!(e instanceof AxiosError && e.response?.status === 404)) throw e
    gone.value = true
    void store.fetchRooms().catch(() => {})
    return
  }
  if (id !== props.roomId) return // another room was opened meanwhile
  if (before !== changes) return load()
  const [r, d] = answers
  const doc = current.value
  room.value = r.data
  documents.value = d.data
  if (doc && !current.value && !deletedHere.has(doc.id)) notice.value = `"${doc.title}" was deleted.`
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
    share.value = leaving.value = gone.value = false
    notice.value = ''
    void run(load)
  },
  { immediate: true },
)

// Without a document in the address, or with one that is gone, show the first.
watch([() => props.documentId, documents], () => {
  if (documents.value.length && !current.value) void open(documents.value[0].id)
})

// The server tells an open document when it ends, but nobody tells the page about new and
// renamed documents. So ask, less often while there is something to work on.
function refresh() {
  if (!room.value || gone.value || document.hidden) return
  if (current.value) load().catch(() => {}) // the document shows itself when the server is away
  else void run(load)
}
let ticks = 0
const timer = setInterval(() => {
  if (!current.value || ++ticks % 3 === 0) refresh()
}, 5000)
window.addEventListener('focus', refresh)
onUnmounted(() => {
  clearInterval(timer)
  window.removeEventListener('focus', refresh)
})

async function mayLeave() {
  if (!unsaved.value || leaving.value || !current.value) return true
  // Changes that are on their way need only a moment.
  await new Promise<void>((resolve) => {
    const stop = watch(unsaved, () => done())
    const timeout = setTimeout(() => done(), 1000)
    const done = () => {
      stop()
      clearTimeout(timeout)
      resolve()
    }
  })
  if (!unsaved.value || !current.value) return true
  return confirm('Your last changes are not saved. Leave and lose them?')
}
onBeforeRouteUpdate(mayLeave)
onBeforeRouteLeave(mayLeave)

async function select(list: HTMLSelectElement) {
  notice.value = ''
  if (await open(list.value)) list.value = props.documentId ?? '' // stayed here
}

/** Sends a change of the list. */
async function change<T>(request: () => Promise<T>) {
  changes++
  try {
    return await request()
  } finally {
    changes++
  }
}

async function addDocument() {
  const title = prompt('Title of the new document')?.trim()
  if (!title) return
  const { data } = await change(() => api.post<Document>(`/rooms/${props.roomId}/documents`, { title }))
  documents.value = [...documents.value.filter((d) => d.id !== data.id), data]
  await open(data.id)
}

async function renameDocument(doc: Document) {
  const title = prompt('New title', doc.title)?.trim()
  if (!title || title === doc.title) return
  const { data } = await change(() => api.put<Document>(`/documents/${doc.id}`, { title }))
  documents.value = documents.value.map((d) => (d.id === data.id ? data : d))
}

async function deleteDocument(doc: Document) {
  if (!confirm(`Delete "${doc.title}" with its versions? This cannot be undone.`)) return
  deletedHere.add(doc.id)
  await change(() => api.delete(`/documents/${doc.id}`))
  documents.value = documents.value.filter((d) => d.id !== doc.id)
  if (!documents.value.length) await open(undefined)
}

/** The server ended the access: the document, the room or the membership is gone. */
async function denied() {
  if (leaving.value) return
  const doc = current.value
  const could = canEdit.value
  await run(load)
  if (gone.value || !room.value?.is_member) share.value = false
  if (gone.value || error.value || !doc) return
  if (!documents.value.some((d) => d.id === doc.id)) {
    // The notice is there already.
  } else if (canEdit.value !== could) {
    // A former editor of a public room. The new role has opened the document again.
  } else if (Date.now() - reopenedAt > 10_000) {
    // For example a former reader of a public room, who may still read it as a visitor.
    reopenedAt = Date.now()
    reopened.value++
  } else {
    error.value = 'You no longer have access to this document. Reload the page to try again.'
  }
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
        <button v-if="room?.is_member && !gone" class="text-sm px-3 py-1.5 rounded border border-gray-300 shrink-0" @click="share = true">
          {{ room.role === 'owner' ? 'Share' : 'Members' }}
        </button>
      </header>

      <div v-if="gone" class="flex-1 flex flex-col items-center justify-center p-6 text-center">
        <p class="text-gray-800 mb-4" role="alert">This room was deleted, or you are not a member of it.</p>
        <router-link to="/" class="btn-primary">To my rooms</router-link>
      </div>

      <div v-if="room && !gone" class="flex items-center gap-1 px-4 py-2 bg-gray-50 border-b border-gray-200">
        <select
          :value="documentId"
          class="min-w-0 flex-1 md:flex-none md:w-64 rounded border border-gray-300 bg-white px-2 py-1.5 text-base md:text-sm"
          aria-label="Document"
          @change="select($event.target as HTMLSelectElement)"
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
      <p v-if="notice" class="m-4 rounded-lg bg-primary-50 px-4 py-2 text-sm text-primary-900" role="status">{{ notice }}</p>
      <DocumentPane
        v-if="room && current && !gone"
        :key="`${current.id} ${canEdit} ${reopened}`"
        :document="current"
        :can-edit="canEdit"
        @denied="denied"
        @unsaved="unsaved = $event"
      />
      <p v-else-if="room && !gone && !error" class="p-6 text-sm text-gray-600">This room has no documents.</p>

      <ShareDialog v-if="share && room" :room="room" @close="share = false" @leaving="leaving = $event" @left="left" />
    </main>
  </div>
</template>
