import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '@/api'
import type { Room } from '@/types'

/** The list of rooms, shared by the sidebar and the start page. */
export const useRoomStore = defineStore('room', () => {
  const rooms = ref<Room[]>([])
  const loaded = ref(false)

  async function fetchRooms() {
    const { data } = await api.get<Room[]>('/rooms')
    rooms.value = data
    loaded.value = true
  }

  async function createRoom(name: string, description: string, isPublic: boolean) {
    const { data } = await api.post<Room>('/rooms', { name, description, is_public: isPublic })
    await fetchRooms()
    return data
  }

  function reset() {
    rooms.value = []
    loaded.value = false
  }

  return { rooms, loaded, fetchRooms, createRoom, reset }
})
