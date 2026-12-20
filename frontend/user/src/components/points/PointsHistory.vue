<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Gift, Ticket, Zap } from 'lucide-vue-next'
import { pointsAPI, type PointsCard, type PointsEntry } from '@/api/points'
import { useUserAuthStore } from '@/stores/userAuth'
import { currentUserToken, isMemberView } from '@/utils/memberView'
import { pointsName } from '@/utils/points'
import PaginationNav from '../PaginationNav.vue'

const props = defineProps<{ tab: 'cards' | 'ledger'; shopAvailable: boolean }>()
const emit = defineEmits<{ show: [card: PointsCard]; shop: [] }>()
const { t, locale } = useI18n()
const auth = useUserAuthStore()
const page = ref(1)
const size = 10
const rows = shallowRef<(PointsCard | PointsEntry)[]>([])
const total = ref(0)
const loading = ref(false)
const failed = ref(false)
const reload = ref(0)
const date = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }))

watch([() => auth.token, page, reload], async ([token, current], _, cleanup) => {
  let alive = true
  cleanup(() => { alive = false })
  rows.value = []
  failed.value = false
  if (isMemberView() || !token) return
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
      <Gift class="size-7 text-[#657ee0]" aria-hidden="true" />
      <p>{{ t(tab === 'cards' ? 'points.noCards' : 'points.noEntries') }}</p>
      <button v-if="shopAvailable" type="button" class="min-h-11 rounded-full border px-5 text-sm font-semibold" @click="emit('shop')">{{ t('points.shop') }}</button>
    </div>
    <ul v-else class="divide-y">
      <li v-for="row in rows" :key="row.id" class="flex items-center gap-3 py-4 text-sm">
        <span class="hidden size-10 shrink-0 place-items-center rounded-xl bg-[#edf1ff] text-[#3954cc] dark:bg-[#263451] dark:text-[#a9bcff] sm:grid">
          <component :is="'cost' in row ? Ticket : row.amount > 0 ? Zap : Gift" class="size-5" aria-hidden="true" />
        </span>
        <div class="min-w-0 flex-1 space-y-1 break-words">
          <strong>{{ 'kind' in row && row.kind !== 'redeem' ? t('points.' + row.kind) : pointsName(row.name, locale) || t('points.redeem') }}</strong>
          <p class="text-xs text-ink-secondary">
            <time :datetime="row.created_at">{{ date.format(new Date(row.created_at)) }}</time>
            <span v-if="'cost' in row"> · {{ t('points.cardNumber', { id: row.id }) }} · {{ t('points.price', { n: row.cost }) }}</span>
          </p>
        </div>
        <button v-if="'cost' in row" type="button" class="min-h-11 rounded-full border px-3 text-xs font-semibold hover:bg-secondary sm:px-4 sm:text-sm"
          @click="emit('show', row)">{{ t('points.viewCode') }}</button>
        <div v-else class="text-right tabular-nums">
          <strong :class="row.amount > 0 ? 'text-success' : ''">{{ row.amount > 0 ? '+' : '' }}{{ row.amount }}</strong>
          <p class="mt-1 text-xs text-ink-secondary">{{ t('points.after', { n: row.balance }) }}</p>
        </div>
      </li>
    </ul>
  </section>
  <PaginationNav compact :current-page="page" :total-pages="Math.ceil(total / size)" :loading="loading" @change-page="page = $event" />
</template>
