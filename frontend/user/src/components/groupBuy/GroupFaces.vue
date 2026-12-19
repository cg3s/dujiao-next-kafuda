<template>
  <div aria-hidden="true" class="inline-flex items-center -space-x-2">
    <span v-for="n in Math.min(size, 5)" :key="n" class="grid size-10 place-items-center rounded-full ring-2 ring-card"
      :class="n <= count ? n === 1 ? 'bg-indigo-600 text-white' : 'bg-teal-600 text-white' : 'border border-dashed border-indigo-400 bg-indigo-100 text-indigo-900'">
      <Smile v-if="n <= count" class="size-6" />
      <Plus v-else class="size-4" />
    </span>
  </div>
</template>
<script setup lang="ts">
import { Plus, Smile } from 'lucide-vue-next'
defineProps<{ count: number; size: number }>()
</script>
