<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { useEditorStore } from '@/stores/editor'

const editorStore = useEditorStore()
const textarea = ref<HTMLTextAreaElement | null>(null)
const localContent = ref(editorStore.content)

onMounted(() => {
  if (textarea.value) {
    textarea.value.focus()
  }
})

watch(localContent, (newContent) => {
  editorStore.setContent(newContent)
})

watch(() => editorStore.content, (newContent) => {
  if (newContent !== localContent.value) {
    localContent.value = newContent
  }
})

function handleKeydown(event: KeyboardEvent) {
  // Tab support in editor
  if (event.key === 'Tab') {
    event.preventDefault()
    const target = event.target as HTMLTextAreaElement
    const start = target.selectionStart
    const end = target.selectionEnd
    localContent.value = localContent.value.substring(0, start) + '  ' + localContent.value.substring(end)
    // Reset cursor position
    requestAnimationFrame(() => {
      target.selectionStart = target.selectionEnd = start + 2
    })
  }
}
</script>

<template>
  <div class="flex flex-col h-full">
    <div class="flex items-center justify-between px-4 py-2 border-b border-gray-200 bg-white">
      <div class="flex items-center space-x-2">
        <span class="text-sm font-medium text-gray-600">Editing:</span>
        <span class="text-sm font-semibold">{{ editorStore.title || 'Untitled' }}</span>
      </div>
      <div class="flex items-center space-x-3">
        <span v-if="editorStore.isConnected" class="flex items-center text-xs text-green-600">
          <span class="w-2 h-2 bg-green-500 rounded-full mr-1"></span>
          Connected
        </span>
        <span v-else class="flex items-center text-xs text-red-500">
          <span class="w-2 h-2 bg-red-500 rounded-full mr-1"></span>
          Disconnected
        </span>
        <span class="text-xs text-gray-400">v{{ editorStore.version }}</span>
      </div>
    </div>
    <textarea
      ref="textarea"
      v-model="localContent"
      class="flex-1 w-full p-4 font-mono text-sm leading-relaxed resize-none outline-none bg-gray-50 text-gray-800"
      placeholder="Start typing your document here... Markdown is supported."
      spellcheck="false"
      @keydown="handleKeydown"
    ></textarea>
  </div>
</template>
