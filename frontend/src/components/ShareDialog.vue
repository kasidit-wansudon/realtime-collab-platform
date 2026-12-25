<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errorText } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type { Invite, Room, RoomMember } from '@/types'
import ModalDialog from './ModalDialog.vue'

const props = defineProps<{ room: Room }>()
const emit = defineEmits<{ close: []; leaving: [now: boolean]; left: [] }>()

const auth = useAuthStore()
const members = ref<RoomMember[]>([])
const role = ref<'editor' | 'viewer'>('editor')
const link = ref('')
const copied = ref(false)
const error = ref('')

async function run(action: () => Promise<unknown>) {
  error.value = ''
  try {
    await action()
  } catch (e) {
    error.value = errorText(e)
  }
}

async function loadMembers() {
  members.value = (await api.get<RoomMember[]>(`/rooms/${props.room.id}/members`)).data
}
onMounted(() => run(loadMembers))

async function createLink() {
  const { data } = await api.post<Invite>(`/rooms/${props.room.id}/invites`, { role: role.value })
  link.value = `${window.location.origin}/join/${data.token}`
  copied.value = false
}

async function copyLink() {
  try {
    await navigator.clipboard.writeText(link.value)
    copied.value = true
  } catch {
    error.value = 'Copying is blocked by the browser. Select the link and copy it by hand.'
  }
}

/** Ends the user's own access. The server closes the open document before it answers. */
async function leave(path: string) {
  emit('leaving', true)
  try {
    await api.delete(path)
  } catch (e) {
    emit('leaving', false)
    throw e
  }
  emit('left')
}

async function remove(member: RoomMember) {
  const self = member.user_id === auth.user?.id
  const question = self
    ? `Leave the room "${props.room.name}"?`
    : `Remove ${member.name} from this room? All invite links made so far stop working.`
  if (!confirm(question)) return
  const path = `/rooms/${props.room.id}/members/${member.user_id}`
  if (self) return leave(path)
  await api.delete(path)
  link.value = ''
  await loadMembers()
}

async function deleteRoom() {
  if (!confirm(`Delete the room "${props.room.name}" with all its documents? This cannot be undone.`)) return
  await leave(`/rooms/${props.room.id}`)
}
</script>

<template>
  <ModalDialog title="Room" @close="emit('close')">
    <p v-if="error" class="mb-3 text-sm text-red-600">{{ error }}</p>

    <h3 class="text-sm font-semibold text-gray-700 mb-2">Members</h3>
    <ul class="divide-y divide-gray-100 mb-5">
      <li v-for="member in members" :key="member.user_id" class="flex items-center justify-between gap-3 py-2 text-sm">
        <div class="min-w-0">
          <div class="truncate">{{ member.name }}</div>
          <div class="truncate text-gray-500">{{ member.email }}</div>
        </div>
        <div class="flex items-center gap-3 shrink-0">
          <span class="text-gray-600">{{ member.role }}</span>
          <button
            v-if="member.role !== 'owner' && (room.role === 'owner' || member.user_id === auth.user?.id)"
            class="text-red-600 hover:underline py-1"
            @click="run(() => remove(member))"
          >
            {{ member.user_id === auth.user?.id ? 'Leave' : 'Remove' }}
          </button>
        </div>
      </li>
    </ul>

    <template v-if="room.role === 'owner'">
      <h3 class="text-sm font-semibold text-gray-700 mb-2">Invite with a link</h3>
      <div class="flex gap-2">
        <select v-model="role" class="input-field" aria-label="Role" @change="link = ''">
          <option value="editor">Can edit</option>
          <option value="viewer">Can read</option>
        </select>
        <button class="btn-primary shrink-0" @click="run(createLink)">Create link</button>
      </div>
      <div v-if="link" class="mt-3">
        <div class="flex gap-2">
          <input :value="link" readonly class="input-field text-sm" aria-label="Invite link" @focus="($event.target as HTMLInputElement).select()" />
          <button class="btn-secondary shrink-0" @click="copyLink">{{ copied ? 'Copied' : 'Copy' }}</button>
        </div>
        <p class="mt-1 text-xs text-gray-500">Everyone with this link can join for seven days.</p>
      </div>
      <button class="mt-6 text-sm text-red-600 hover:underline" @click="run(deleteRoom)">Delete this room</button>
    </template>
  </ModalDialog>
</template>
