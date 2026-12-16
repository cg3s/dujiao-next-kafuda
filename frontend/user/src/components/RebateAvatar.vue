<script setup lang="ts">
defineProps<{ alias: string }>()
const colors = ['#818cf8', '#46c9ab', '#ffae63', '#b088f2', '#68bafa', '#ff849e']
</script>

<template>
  <svg
    aria-hidden="true"
    viewBox="0 0 32 32"
    class="shrink-0 rounded-full"
    :style="{ color: colors[alias.charCodeAt(0) % colors.length] }"
  >
    <circle cx="16" cy="16" r="16" fill="currentColor" fill-opacity=".21" />
    <path d="M6 17Q6 6 16 6T26 17V27H6Z" fill="currentColor" />
    <path d="M3 27Q16 18 29 27V32H3Z" fill="currentColor" />
    <path d="M3 27Q16 18 29 27V32H3Z" fill="#12224b" fill-opacity=".27" />
    <path d="M12 15v1m8-1v1m-6 3q2 2 4 0" stroke="#12224b" stroke-width="2" stroke-linecap="round" fill="none" />
  </svg>
</template>
