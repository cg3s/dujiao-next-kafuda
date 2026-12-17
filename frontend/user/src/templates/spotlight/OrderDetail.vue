<template>
  <OrderDetailView class="sp-container sp-transaction sp-order">
    <template #order-reward="{ order }">
      <SpotlightOrderReward
        v-if="order.status === 'completed' || order.status === 'delivered'"
        :order-no="order.order_no"
      />
    </template>
  </OrderDetailView>
</template>

<script setup lang="ts">
import OrderDetailView from '../../views/OrderDetail.vue'
import SpotlightOrderReward from './components/SpotlightOrderReward.vue'
</script>
