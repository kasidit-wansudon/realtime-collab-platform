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
      v-for="person in people.slice(0, 5)"
      :key="person.id"
      class="w-8 h-8 -ml-1 rounded-full flex items-center justify-center text-white text-xs font-medium ring-2 ring-white"
      :style="{ backgroundColor: person.color }"
      :title="person.name"
    >
      {{ initials(person.name) }}
    </li>
    <li v-if="people.length > 5" class="self-center ml-1 text-xs text-gray-600">+{{ people.length - 5 }}</li>
  </ul>
</template>
