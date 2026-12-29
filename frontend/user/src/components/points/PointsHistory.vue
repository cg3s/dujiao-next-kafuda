<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Gift } from 'lucide-vue-next'
import { pointsAPI, type PointsCard, type PointsEntry } from '@/api/points'
import { useUserAuthStore } from '@/stores/userAuth'
import { currentUserToken } from '@/utils/memberView'
import { pointsName } from '@/utils/points'
import { queryPage, usePageState } from '@/composables/usePageQuery'
import PaginationNav from '../PaginationNav.vue'
import PointsSourceIcon from './PointsSourceIcon.vue'

const props = defineProps<{ tab: 'cards' | 'ledger'; shopAvailable: boolean }>()
const emit = defineEmits<{ show: [card: PointsCard]; shop: [] }>()
const { t, locale } = useI18n()
const auth = useUserAuthStore()
const page = ref(1)
usePageState({ [props.tab === 'cards' ? 'cardsPage' : 'ledgerPage']: queryPage(page) })
const size = 10
const rows = shallowRef<(PointsCard | PointsEntry)[]>([])
const total = ref(0)
const loading = ref(false)
const failed = ref(false)
const reload = ref(0)
const date = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }))

function title(row: PointsEntry | PointsCard) {
  if ('cost' in row || row.kind === 'redeem') return pointsName(row.name, locale.value) || t('points.redeem')
  if (row.kind === 'backfill') return t('points.backfill')
  if (row.kind === 'adjustment') {
    const label = t(row.amount < 0 ? 'points.reversed' : 'points.restored')
    return row.source_kind ? label + ' · ' + t('points.sources.' + row.source_kind) : label
  }
  return t('points.sources.' + row.kind)
}

watch([() => auth.token, page, reload], async ([token, current], _, cleanup) => {
  let alive = true
  cleanup(() => { alive = false })
  rows.value = []
  failed.value = false
  if (!token) return
  loading.value = true
  try {
    const request = props.tab === 'cards' ? pointsAPI.cards : pointsAPI.ledger
    const result = await request(token, current, size)
    if (!alive || token !== currentUserToken()) return
    rows.value = result.items || []
    total.value = result.total
  } catch {
    if (alive) failed.value = true
  } finally {
    if (alive) loading.value = false
  }
}, { immediate: true, flush: 'sync' })
</script>

<template>
  <section class="rounded-[18px] border bg-card px-4 shadow-sm">
    <div v-if="failed" role="alert" class="py-6 text-center">
      {{ t('points.loadFailed') }}
      <button type="button" class="min-h-11 px-2 font-semibold underline" @click="reload++">{{ t('points.retry') }}</button>
    </div>
    <p v-else-if="loading" role="status" class="py-8 text-center text-sm text-ink-secondary">{{ t('common.loading') }}</p>
    <div v-else-if="!rows.length" class="grid justify-items-center gap-3 py-8">
      <Gift class="size-7 text-emerald-600/80 dark:text-emerald-400/80" aria-hidden="true" />
      <p>{{ t(tab === 'cards' ? 'points.noCards' : 'points.noEntries') }}</p>
      <button v-if="shopAvailable" type="button" class="min-h-11 rounded-full border px-5 text-sm font-semibold" @click="emit('shop')">{{ t('points.shop') }}</button>
    </div>
    <ul v-else class="divide-y">
      <li v-for="row in rows" :key="row.id" class="flex items-center gap-3 py-4 text-sm">
        <PointsSourceIcon :kind="'cost' in row ? 'card' : row.source_kind ?? row.kind" class="max-[360px]:hidden" />
        <div class="min-w-0 flex-1 space-y-1 break-words">
          <strong>{{ title(row) }}</strong>
          <p class="text-xs text-ink-secondary">
            <time :datetime="row.created_at">{{ date.format(new Date(row.created_at)) }}</time>
            <span v-if="'cost' in row"> · {{ t('points.cardNumber', { id: row.id }) }} · {{ t('points.price', { n: row.cost }) }}</span>
          </p>
        </div>
        <button v-if="'cost' in row" type="button" class="min-h-11 rounded-full border px-3 text-xs font-semibold hover:bg-secondary sm:px-4 sm:text-sm"
          @click="emit('show', row)">{{ t('points.viewCode') }}</button>
        <div v-else-if="'amount' in row" class="text-right tabular-nums">
          <strong :class="row.amount > 0 ? 'text-success' : row.kind === 'adjustment' ? 'text-destructive' : ''">{{ row.amount > 0 ? '+' : '' }}{{ row.amount }}</strong>
          <p class="mt-1 text-xs text-ink-secondary">{{ t('points.after', { n: row.balance }) }}</p>
        </div>
      </li>
    </ul>
  </section>
  <PaginationNav compact :current-page="page" :total-pages="Math.ceil(total / size)" :loading="loading" @change-page="page = $event" />
</template>
