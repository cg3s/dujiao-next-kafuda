<script setup lang="ts">
import NotFoundView from '@/views/NotFound.vue'
</script>

<template>
  <NotFoundView class="au-container au-transaction" />
</template>

<style scoped>
.au-transaction :deep(.theme-float) {
  background: radial-gradient(ellipse at 50% 0%, var(--au-brand-glow), transparent 62%), var(--au-bg-surface);
}
.au-transaction :deep(.theme-float > p:first-child) {
  color: var(--au-brand);
}
</style>
