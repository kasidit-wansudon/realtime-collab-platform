<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap } from '@codemirror/autocomplete'
import { defaultKeymap } from '@codemirror/commands'
import { markdown } from '@codemirror/lang-markdown'
import {
  bracketMatching,
  defaultHighlightStyle,
  foldGutter,
  foldKeymap,
  indentOnInput,
  syntaxHighlighting,
} from '@codemirror/language'
import { highlightSelectionMatches, searchKeymap } from '@codemirror/search'
import { EditorState } from '@codemirror/state'
import {
  crosshairCursor,
  drawSelection,
  dropCursor,
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  highlightSpecialChars,
  keymap,
  lineNumbers,
  placeholder,
  rectangularSelection,
} from '@codemirror/view'
import { yCollab, ySyncAnnotation, yUndoManagerKeymap } from 'y-codemirror.next'
import type { Awareness } from 'y-protocols/awareness'
import type * as Y from 'yjs'

/** In bytes. The server takes a saved version of up to 4 MB. */
const MAX_TEXT = 4_000_000

const props = defineProps<{ text: Y.Text; awareness: Awareness; readOnly: boolean }>()
const emit = defineEmits<{ full: [now: boolean] }>()
const host = ref<HTMLDivElement>()
let view: EditorView | undefined

/** Refuses what would make the text too large. Changes of others always have to pass. */
const limit = EditorState.changeFilter.of((tr) => {
  if (!tr.docChanged || tr.annotation(ySyncAnnotation)) return true
  const { newDoc, startState } = tr
  const full =
    newDoc.length > startState.doc.length &&
    newDoc.length * 3 > MAX_TEXT && // a character has at most three bytes
    new TextEncoder().encode(newDoc.toString()).length > MAX_TEXT
  emit('full', full)
  return !full
})

// basicSetup of CodeMirror without its undo history. That one also holds the changes of the
// other people and would take them back; the undo of yCollab knows only the user's own.
const setup = [
  lineNumbers(),
  highlightActiveLineGutter(),
  highlightSpecialChars(),
  foldGutter(),
  drawSelection(),
  dropCursor(),
  EditorState.allowMultipleSelections.of(true),
  indentOnInput(),
  syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
  bracketMatching(),
  closeBrackets(),
  autocompletion(),
  rectangularSelection(),
  crosshairCursor(),
  highlightActiveLine(),
  highlightSelectionMatches(),
  keymap.of([
    ...yUndoManagerKeymap,
    // Would underline in a page, or show its source.
    { key: 'Mod-u', run: () => true },
    ...closeBracketsKeymap,
    ...defaultKeymap,
    ...searchKeymap,
    ...foldKeymap,
    ...completionKeymap,
  ]),
]

onMounted(() => {
  view = new EditorView({
    parent: host.value,
    state: EditorState.create({
      doc: props.text.toString(),
      extensions: [
        setup,
        limit,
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
