<script setup lang="ts">
export interface Person {
  id: number
  name: string
  color: string
}

defineProps<{ people: Person[] }>()

function initials(name: string) {
  return name
    .split(/\s+/)
    .map((word) => [...word][0] ?? '')
    .join('')
    .slice(0, 2)
    .toUpperCase()
}
</script>

<template>
  <ul class="flex pl-1" aria-label="People in this document">
    <li
      v-for="(person, i) in people.slice(0, 5)"
      :key="person.id"
      class="w-8 h-8 -ml-1 shrink-0 rounded-full items-center justify-center text-white text-xs font-medium ring-2 ring-white"
      :class="i < 2 ? 'flex' : 'hidden sm:flex'"
      :style="{ backgroundColor: person.color }"
      :title="person.name"
    >
      {{ initials(person.name) }}
    </li>
    <li v-if="people.length > 5" class="hidden sm:block self-center ml-1 text-xs text-gray-600">+{{ people.length - 5 }}</li>
    <!-- A phone has room for two. -->
    <li v-if="people.length > 2" class="sm:hidden self-center ml-1 text-xs text-gray-600">+{{ people.length - 2 }}</li>
  </ul>
</template>
