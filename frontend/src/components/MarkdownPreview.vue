<script setup lang="ts">
import { computed } from 'vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'

const props = defineProps<{ content: string }>()

const html = computed(() => DOMPurify.sanitize(marked.parse(props.content, { async: false })))
</script>

<template>
  <div class="h-full overflow-y-auto bg-white p-4 md:p-6">
    <p v-if="!content.trim()" class="text-gray-500 text-sm">The preview appears here.</p>
    <div v-else class="prose prose-sm max-w-none break-words" v-html="html"></div>
  </div>
</template>
