import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useRoomStore } from '@/stores/room'

export function useRoom() {
  const store = useRoomStore()
  const router = useRouter()

  const rooms = computed(() => store.rooms)
  const currentRoom = computed(() => store.currentRoom)
  const loading = computed(() => store.loading)
  const documents = computed(() => store.documents)

  async function loadRooms() {
    await store.fetchRooms()
  }

  async function loadRoom(id: string) {
    await store.fetchRoom(id)
    await store.fetchDocuments(id)
  }

  async function createRoom(name: string, description: string, isPublic: boolean) {
    const room = await store.createRoom(name, description, isPublic)
    await router.push(`/editor/${room.id}`)
    return room
  }

  async function deleteRoom(id: string) {
    await store.deleteRoom(id)
  }

  async function inviteUser(roomId: string, email: string, role: string) {
    await store.inviteUser(roomId, email, role)
  }

  async function createDocument(roomId: string, title: string) {
    return await store.createDocument(roomId, title)
  }

  return {
    rooms,
    currentRoom,
    loading,
    documents,
    loadRooms,
    loadRoom,
    createRoom,
    deleteRoom,
    inviteUser,
    createDocument,
  }
}
