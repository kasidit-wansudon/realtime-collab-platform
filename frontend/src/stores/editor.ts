import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { PresenceInfo } from '@/types'

export const useEditorStore = defineStore('editor', () => {
  const content = ref('')
  const title = ref('')
  const documentId = ref<string | null>(null)
  const isConnected = ref(false)
  const isSaving = ref(false)
  const lastSaved = ref<Date | null>(null)
  const collaborators = ref<PresenceInfo[]>([])
  const version = ref(1)

  const markdownPreview = computed(() => content.value)
  const collaboratorCount = computed(() => collaborators.value.length)

  function setContent(newContent: string) {
    content.value = newContent
  }

  function setTitle(newTitle: string) {
    title.value = newTitle
  }

  function setConnected(connected: boolean) {
    isConnected.value = connected
  }

  function updateCollaborators(users: PresenceInfo[]) {
    collaborators.value = users
  }

  function markSaved() {
    isSaving.value = false
    lastSaved.value = new Date()
    version.value++
  }

  function reset() {
    content.value = ''
    title.value = ''
    documentId.value = null
    isConnected.value = false
    collaborators.value = []
    version.value = 1
  }

  return {
    content,
    title,
    documentId,
    isConnected,
    isSaving,
    lastSaved,
    collaborators,
    version,
    markdownPreview,
    collaboratorCount,
    setContent,
    setTitle,
    setConnected,
    updateCollaborators,
    markSaved,
    reset,
  }
})
