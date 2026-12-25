<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight } from 'lucide-vue-next'
import { rewardsAt, teamSize, type Offer } from '@/utils/groupBuy'

const props = defineProps<{ offer?: Offer; joinOnly: boolean; ends: string }>()
const { t } = useI18n()
const size = computed(() => props.offer ? teamSize(props.offer) : 2)
const people = ref(size.value)
const tier = computed(() => props.offer && rewardsAt(props.offer, people.value))
const steps = computed(() => [
  [t('groupBuy.stepPurchase'), props.offer?.open_hours
    ? t('groupBuy.openWindow', { hours: props.offer.open_hours }) : t('groupBuy.stepDelivery')],
  [t('groupBuy.stepInvite'), props.offer
    ? t(props.offer.invite_hours % 24 === 0 ? 'groupBuy.joinDays' : 'groupBuy.joinHours', {
      count: props.offer.invite_hours % 24 === 0 ? props.offer.invite_hours / 24 : props.offer.invite_hours,
    }) : t('groupBuy.stepFirst')],
  [t('groupBuy.stepReceive'), props.offer
    ? t('groupBuy.stepConfirm', { hours: props.offer.confirm_hours }) : t('groupBuy.stepCheck')],
])
</script>

<template>
  <section v-if="tier" class="rounded-3xl border bg-card p-5 sm:p-6">
    <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
      <h2 class="text-lg font-bold">{{ t('groupBuy.estimate') }}</h2>
      <span class="text-xs text-muted-foreground">{{ t('groupBuy.includesLeader') }}</span>
    </div>
    <div class="mt-4 flex flex-wrap items-center justify-between gap-4">
      <div class="flex w-full gap-1 rounded-2xl bg-secondary p-1 sm:w-auto" role="group" :aria-label="t('groupBuy.includesLeader')">
        <button v-for="n in size - 1" :key="n" type="button" :aria-pressed="people === n + 1"
          class="min-h-11 flex-1 rounded-xl px-1 text-sm font-semibold sm:min-w-20 sm:px-3"
          :class="people === n + 1 ? 'bg-emerald-600 text-white shadow-sm' : 'hover:bg-background'"
          @click="people = n + 1">{{ t('groupBuy.people', { count: n + 1 }) }}</button>
      </div>
      <div aria-live="polite" class="flex flex-wrap gap-x-6 gap-y-2 text-sm tabular-nums">
        <span>{{ t('groupBuy.leader') }} <strong class="text-xl text-emerald-700 dark:text-emerald-300">¥{{ tier.leader_reward }}</strong></span>
        <span>{{ t('groupBuy.perMember') }} <strong class="text-xl text-emerald-700 dark:text-emerald-400">¥{{ tier.member_reward }}</strong></span>
      </div>
    </div>
    <p class="mt-3 text-xs leading-relaxed text-muted-foreground">{{ t('groupBuy.tierNote') }}</p>
  </section>
  <footer v-if="!joinOnly" class="space-y-4">
    <ol class="grid gap-5 rounded-3xl border bg-secondary/40 p-5 sm:grid-cols-3 sm:p-6">
      <li v-for="([label, text], i) in steps" :key="i" class="flex items-start gap-3">
        <span class="grid size-8 shrink-0 place-items-center rounded-full bg-emerald-500/10 text-sm font-bold text-emerald-700 dark:text-emerald-300">{{ i + 1 }}</span>
        <div>
          <h3 class="text-sm font-bold">{{ label }}</h3>
          <p class="mt-1 text-xs leading-relaxed text-muted-foreground">{{ text }}</p>
        </div>
      </li>
    </ol>
    <div class="flex flex-wrap items-center justify-between gap-x-3 text-sm">
      <span v-if="ends" class="text-muted-foreground">{{ t('groupBuy.openBy', { date: ends }) }}</span>
      <RouterLink to="/me/orders" class="ml-auto inline-flex min-h-11 items-center gap-1 font-semibold hover:underline">
        {{ t('groupBuy.checkOrders') }}<ChevronRight class="size-4" />
      </RouterLink>
    </div>
  </footer>
</template>
