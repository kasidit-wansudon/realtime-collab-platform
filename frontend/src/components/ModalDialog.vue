<script setup lang="ts">
import { onMounted, ref } from 'vue'

defineProps<{ title: string }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()

onMounted(() => dialog.value?.showModal())
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      class="w-[calc(100vw-2rem)] max-w-lg max-h-[85dvh] overflow-y-auto rounded-xl p-0 text-gray-900 shadow-xl backdrop:bg-black/50"
      @close="emit('close')"
      @click.self="dialog?.close()"
    >
      <div class="p-6">
        <div class="flex items-center justify-between mb-4">
          <h2 class="text-lg font-bold">{{ title }}</h2>
          <button class="text-gray-500 hover:text-gray-800 px-2 py-1 -mr-2" @click="dialog?.close()">Close</button>
        </div>
        <slot />
      </div>
    </dialog>
  </Teleport>
</template>
