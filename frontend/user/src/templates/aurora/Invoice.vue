<script setup lang="ts">
import InvoiceView from '@/views/Invoice.vue'
</script>

<template>
  <InvoiceView class="au-service" card-class="au-card" rail-class="au-service-options" />
</template>

<style scoped>
@media (max-width: 639px) {
  .au-service :deep(h1) {
    font-size: 1.25rem;
    text-wrap: balance;
  }
  .au-service :deep(.au-card .grid-cols-2) {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
  }
  .au-service :deep(.au-card .grid-cols-2 button) {
    min-height: 2.75rem;
  }
  .au-service :deep(.au-card button .truncate) {
    white-space: normal;
  }
  .au-service :deep(.au-card .items-baseline) {
    flex-wrap: wrap;
    gap: .25rem;
  }
  .au-service :deep(.au-card table) {
    min-width: 0;
    table-layout: fixed;
    font-size: 0.6875rem;
  }
  .au-service :deep(.au-card :is(th, td)) {
    padding-inline: .2rem;
    vertical-align: top;
  }
  .au-service :deep(.au-card :is(th, td):nth-child(2)) {
    text-align: center;
  }
}
</style>
