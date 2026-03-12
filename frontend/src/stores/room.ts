import { defineStore } from 'pinia'
import { ref } from 'vue'
import axios from 'axios'
import type { Room, RoomMember, Document } from '@/types'

export const useRoomStore = defineStore('room', () => {
  const rooms = ref<Room[]>([])
  const currentRoom = ref<Room | null>(null)
  const members = ref<RoomMember[]>([])
  const documents = ref<Document[]>([])
  const loading = ref(false)

  async function fetchRooms(): Promise<void> {
    loading.value = true
    try {
      const { data } = await axios.get<Room[]>('/api/rooms')
      rooms.value = data ?? []
    } finally {
      loading.value = false
    }
  }

  async function fetchRoom(id: string): Promise<void> {
    const { data } = await axios.get<Room>(`/api/rooms/${id}`)
    currentRoom.value = data
  }

  async function createRoom(name: string, description: string, isPublic: boolean): Promise<Room> {
    const { data } = await axios.post<Room>('/api/rooms', { name, description, is_public: isPublic })
    rooms.value.push(data)
    return data
  }

  async function deleteRoom(id: string): Promise<void> {
    await axios.delete(`/api/rooms/${id}`)
    rooms.value = rooms.value.filter((r) => r.id !== id)
  }

  async function fetchMembers(roomId: string): Promise<void> {
    const { data } = await axios.get<RoomMember[]>(`/api/rooms/${roomId}/members`)
    members.value = data
  }

  async function inviteUser(roomId: string, email: string, role: string): Promise<void> {
    await axios.post(`/api/rooms/${roomId}/invite`, { email, role })
  }

  async function fetchDocuments(roomId: string): Promise<void> {
    const { data } = await axios.get<Document[]>(`/api/rooms/${roomId}/documents`)
    documents.value = data ?? []
  }

  async function createDocument(roomId: string, title: string): Promise<Document> {
    const { data } = await axios.post<Document>(`/api/rooms/${roomId}/documents`, { title })
    documents.value.push(data)
    return data
  }

  return {
    rooms,
    currentRoom,
    members,
    documents,
    loading,
    fetchRooms,
    fetchRoom,
    createRoom,
    deleteRoom,
    fetchMembers,
    inviteUser,
    fetchDocuments,
    createDocument,
  }
})
