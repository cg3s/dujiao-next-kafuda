<script setup lang="ts">
import {
  BadgeCheck, Building2, CalendarCheck, Clover, Gift, HandCoins, PartyPopper, ShoppingBag, Star, Ticket, UsersRound, Wallet, Zap,
} from 'lucide-vue-next'
import type { PointsEntry } from '@/api/points'

const props = defineProps<{ kind: PointsEntry['kind'] | 'card' }>()
const icons = {
  registration: PartyPopper, order: ShoppingBag, recharge: Wallet, commission: HandCoins, checkin: CalendarCheck,
  first_order: BadgeCheck, first_recharge: BadgeCheck, review: Star, group_buy: UsersRound,
  enterprise: Building2, lottery: Clover, adjustment: Zap, backfill: Zap, redeem: Gift, card: Ticket,
}
function tone() {
  if (['recharge', 'first_recharge', 'lottery'].includes(props.kind)) return 'text-[#07755c] dark:text-[#61d8b3]'
  if (['commission', 'group_buy', 'enterprise'].includes(props.kind)) return 'text-[#0d8a62] dark:text-[#5eead4]'
  if (['registration', 'checkin', 'review'].includes(props.kind)) return 'text-[#b3610a] dark:text-[#ffd278]'
  return 'text-[#0c7c59] dark:text-[#34d399]'
}
</script>

<template>
  <span class="grid size-9 shrink-0 place-items-center rounded-xl bg-current/10 sm:size-10" :class="tone()">
    <component :is="icons[kind] ?? Zap" class="size-[19px] sm:size-5" aria-hidden="true" />
  </span>
</template>
