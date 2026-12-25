<script setup lang="ts">
import { onMounted, ref } from 'vue'

/** A locked dialog cannot be closed by its user, only by its content. */
const props = defineProps<{ title: string; locked?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()

/** Browsers close a dialog at the second Escape, whatever the page says. */
function closed() {
  if (props.locked) dialog.value?.showModal()
  else emit('close')
}

onMounted(() => dialog.value?.showModal())
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      class="w-[calc(100vw-2rem)] max-w-lg max-h-[85dvh] overflow-y-auto rounded-xl p-0 text-gray-900 shadow-xl backdrop:bg-black/50"
      @close="closed"
      @cancel="locked && $event.preventDefault()"
      @click.self="locked || dialog?.close()"
    >
      <div class="p-6">
        <div class="flex items-center justify-between mb-4">
          <h2 class="text-lg font-bold">{{ title }}</h2>
          <button v-if="!locked" class="text-gray-500 hover:text-gray-800 px-2 py-1 -mr-2" @click="dialog?.close()">Close</button>
        </div>
        <slot />
      </div>
    </dialog>
  </Teleport>
</template>
