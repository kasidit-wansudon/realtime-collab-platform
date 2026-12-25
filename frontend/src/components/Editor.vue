<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { markdown } from '@codemirror/lang-markdown'
import { EditorState } from '@codemirror/state'
import { EditorView, keymap, placeholder } from '@codemirror/view'
import { basicSetup } from 'codemirror'
import { yCollab, yUndoManagerKeymap } from 'y-codemirror.next'
import type { Awareness } from 'y-protocols/awareness'
import type * as Y from 'yjs'

const props = defineProps<{ text: Y.Text; awareness: Awareness; readOnly: boolean }>()
const host = ref<HTMLDivElement>()
let view: EditorView | undefined

onMounted(() => {
  view = new EditorView({
    parent: host.value,
    state: EditorState.create({
      doc: props.text.toString(),
      extensions: [
        // Before basicSetup: undo must only take back the user's own changes.
        keymap.of(yUndoManagerKeymap),
        basicSetup,
        markdown(),
        EditorView.lineWrapping,
        EditorView.contentAttributes.of({ 'aria-label': 'Document text' }),
        placeholder(props.readOnly ? 'This document is empty.' : 'Start writing. Markdown is supported.'),
        EditorState.readOnly.of(props.readOnly),
        yCollab(props.text, props.awareness),
      ],
    }),
  })
  if (!props.readOnly) view.focus()
})

onBeforeUnmount(() => view?.destroy())
</script>

<template>
  <div ref="host" class="h-full overflow-hidden bg-white"></div>
</template>
