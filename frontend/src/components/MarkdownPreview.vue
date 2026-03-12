<script setup lang="ts">
import { computed } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import { useEditorStore } from '@/stores/editor'

const editorStore = useEditorStore()

const renderedHtml = computed(() => {
  if (!editorStore.content) return '<p class="text-gray-400">Preview will appear here...</p>'
  const raw = marked.parse(editorStore.content) as string
  return DOMPurify.sanitize(raw)
})
</script>

<template>
  <div class="flex flex-col h-full">
    <div class="px-4 py-2 border-b border-gray-200 bg-white">
      <span class="text-sm font-medium text-gray-600">Preview</span>
    </div>
    <div
      class="flex-1 p-6 overflow-y-auto prose prose-sm max-w-none"
      v-html="renderedHtml"
    ></div>
  </div>
</template>
