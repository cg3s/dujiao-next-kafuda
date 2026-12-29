<template>
  <InvoiceCheckout :key="JSON.stringify([route.path, route.query.guest])" :order-no="String(route.params.order_no)" :guest="route.query.guest === '1'" />
</template>

<script setup lang="ts">
import { useRoute } from 'vue-router'
import InvoiceCheckout from '@/components/checkout/InvoiceCheckout.vue'

const route = useRoute()
</script>
