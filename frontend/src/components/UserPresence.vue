<script setup lang="ts">
import { useEditorStore } from '@/stores/editor'

const editorStore = useEditorStore()

const colors = [
  'bg-blue-500', 'bg-green-500', 'bg-yellow-500', 'bg-purple-500',
  'bg-pink-500', 'bg-indigo-500', 'bg-red-500', 'bg-teal-500',
]

function getColor(index: number): string {
  return colors[index % colors.length]
}

function getInitials(name: string): string {
  return name
    .split(' ')
    .map((n) => n[0])
    .join('')
    .toUpperCase()
    .slice(0, 2)
}
</script>

<template>
  <div class="flex items-center space-x-1">
    <div
      v-for="(user, index) in editorStore.collaborators"
      :key="user.user_id"
      :class="getColor(index)"
      class="w-8 h-8 rounded-full flex items-center justify-center text-white text-xs font-medium -ml-1 first:ml-0 ring-2 ring-white"
      :title="user.name"
    >
      {{ getInitials(user.name || 'U') }}
    </div>
    <span
      v-if="editorStore.collaboratorCount > 0"
      class="text-xs text-gray-500 ml-2"
    >
      {{ editorStore.collaboratorCount }} online
    </span>
  </div>
</template>
