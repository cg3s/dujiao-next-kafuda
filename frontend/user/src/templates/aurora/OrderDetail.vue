<script setup lang="ts">
import OrderDetailView from '@/views/OrderDetail.vue'
import OrderReward from '../spotlight/components/SpotlightOrderReward.vue'
</script>

<template>
  <OrderDetailView class="au-container au-transaction">
    <template #order-reward="{ order, adminAssist }">
      <OrderReward
        v-if="order.status === 'completed' || order.status === 'delivered'"
        :order-no="order.order_no"
        :admin-assist="adminAssist"
        :assist-chances="order.assist_preview?.lottery_chances"
      />
    </template>
  </OrderDetailView>
</template>
