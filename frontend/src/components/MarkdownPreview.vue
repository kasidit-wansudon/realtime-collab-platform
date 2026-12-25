<script setup lang="ts">
import { computed } from 'vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'

const props = defineProps<{ content: string }>()

// Everybody can write into the HTML of a document. It must not look like a part of this
// page: no forms, and nothing that can be placed over the rest.
const purify = DOMPurify(window)
purify.addHook('afterSanitizeAttributes', (node) => {
  // The boxes of a task list are the only fields.
  if (node.nodeName !== 'INPUT') return
  if (node.getAttribute('type') === 'checkbox') node.setAttribute('disabled', '')
  else node.remove()
})
const FORBIDDEN = {
  FORBID_TAGS: ['style', 'form', 'button', 'textarea', 'select', 'dialog'],
  FORBID_ATTR: ['style', 'class', 'popover'],
}

const html = computed(() => purify.sanitize(marked.parse(props.content, { async: false }), FORBIDDEN))
</script>

<template>
  <div class="h-full overflow-y-auto bg-white p-4 md:p-6">
    <p v-if="!content.trim()" class="text-gray-500 text-sm">The preview appears here.</p>
    <div v-else class="prose prose-sm max-w-none break-words" v-html="html"></div>
  </div>
</template>
