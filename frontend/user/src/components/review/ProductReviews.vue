<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { BadgeCheck, ChevronDown, ChevronRight, ShieldCheck, Star, X } from 'lucide-vue-next'
import { DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle, DialogTrigger } from 'reka-ui'
import { getProductReviews, type ProductReviews } from '../../api/review'
import { useAppStore } from '../../stores/app'
import { rebateRelativeTime } from '../../utils/rebateBar'
import { reviewGroups, type ReviewGroup } from '../../utils/reviews'
import { queryChoice, queryFlag, queryPage, usePageState } from '../../composables/usePageQuery'
import RebateAvatar from '../RebateAvatar.vue'
import ReviewContent from './ReviewContent.vue'
import ReviewStars from './ReviewStars.vue'

const props = defineProps<{ productId: number; title: string }>()
const app = useAppStore()
const { t, locale } = useI18n()
const data = ref<ProductReviews>()
const group = ref<ReviewGroup>()
const groups = computed(() => reviewGroups.filter(key => data.value?.groups?.includes(key)))
const low = ref(false)
const open = ref(false)
const busy = ref(false)
const failed = ref(false)
const average = computed(() => Number(data.value?.average || 0).toFixed(1))
const page = ref(1)
let request = 0
let retryPage = 1
const eligible = () => props.productId > 0 && !app.isResellerTenant
usePageState({ reviews: queryFlag(open) }, { enabled: eligible })
usePageState({
  reviewGroup: queryChoice(group, reviewGroups),
  low: queryFlag(low),
  reviewPage: queryPage(page),
}, { enabled: eligible, onRestore: () => { void load(page.value) } })

async function load(next: number, append = false) {
  const current = ++request
  retryPage = next
  busy.value = true
  failed.value = false
  if (!append && data.value) {
    data.value.items = []
  }
  try {
    const result = await getProductReviews(props.productId, next, group.value, low.value)
    if (current !== request) return
    const rows = result.items || []
    if (append && data.value) {
      const seen = new Set(data.value.items.map(row => row.id))
      result.items = data.value.items.concat(rows.filter(row => !seen.has(row.id)))
    } else result.items = rows
    data.value = result
    page.value = next
  } catch {
    if (current === request) failed.value = true
  } finally {
    if (current === request) busy.value = false
  }
}

watch([() => props.productId, () => app.isResellerTenant, locale], () => {
  ++request
  data.value = undefined
  if (eligible()) void load(page.value)
}, { immediate: true })
onScopeDispose(() => { ++request })

function filter(nextGroup?: ReviewGroup, onlyLow = false) {
  group.value = nextGroup
  low.value = onlyLow
  page.value = 1
  void load(1)
}
</script>

<template>
  <DialogRoot v-if="data?.enabled && data.count > 0" v-model:open="open">
    <DialogTrigger
      class="group my-1 inline-flex min-h-9 max-w-full flex-wrap items-center gap-1.5 rounded-lg text-sm text-muted-foreground transition-colors hover:text-foreground"
      :aria-label="t('reviews.open', { score: average, n: data.count })">
      <Star class="size-4 fill-current text-amber-500 dark:text-amber-400" aria-hidden="true" />
      <strong class="font-bold tabular-nums text-foreground">{{ average }}</strong>
      <span class="mx-0.5 h-3 w-px bg-border" aria-hidden="true" />
      {{ t('reviews.count', data.count) }}
      <ChevronRight class="size-3.5 transition-transform motion-safe:group-hover:translate-x-0.5" aria-hidden="true" />
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-[10002] bg-black/35 backdrop-blur-xs" />
      <DialogContent class="review-drawer fixed inset-x-0 bottom-0 z-[10003] flex max-h-[90dvh] flex-col overflow-hidden rounded-t-[26px] bg-card text-card-foreground shadow-2xl max-sm:rounded-b-none! sm:inset-y-0 sm:left-auto sm:max-h-none sm:w-[min(560px,92vw)] sm:rounded-l-3xl sm:rounded-r-none!">
        <header class="flex items-center justify-between gap-4 border-b px-5 py-4 sm:px-6">
          <div class="min-w-0">
            <DialogTitle class="text-lg font-bold tracking-tight">{{ t('reviews.title') }}</DialogTitle>
            <DialogDescription class="truncate text-sm text-muted-foreground">{{ title }}</DialogDescription>
          </div>
          <DialogClose :aria-label="t('common.close')" class="grid size-10 shrink-0 place-items-center rounded-full bg-muted">
            <X class="size-5" />
          </DialogClose>
        </header>
        <div class="overflow-y-auto overscroll-contain p-4 pb-[calc(env(safe-area-inset-bottom)+1.5rem)] sm:px-6 sm:pt-5">
          <div class="flex items-center gap-5 rounded-[20px] bg-gradient-to-br from-emerald-500/10 to-emerald-500/5 p-4 sm:gap-9 sm:p-5">
            <div class="min-w-0">
              <div class="tabular-nums"><strong class="text-[40px] font-bold leading-none tracking-tighter">{{ average }}</strong>
                <span class="ml-1 text-sm text-muted-foreground">/ 5</span>
              </div>
              <ReviewStars :value="Number(average)" class="mt-1.5 text-base" />
              <div class="text-xs text-muted-foreground">{{ t('reviews.count', data.count) }}</div>
            </div>
            <div class="min-w-0 flex-1 space-y-1.5 text-xs tabular-nums text-muted-foreground">
              <div v-for="n in [5,4,3,2,1]" :key="n" class="flex items-center gap-2">
                <span>{{ n }}<span class="sr-only">{{ t('reviews.starUnit') }}</span></span>
                <div aria-hidden="true" class="h-1.5 flex-1 overflow-hidden rounded-full bg-emerald-800/10 dark:bg-white/10">
                  <div class="h-full rounded-full bg-emerald-700/75 dark:bg-emerald-400/80" :style="{width: ((data.distribution[n-1] || 0) / data.count) * 100 + '%'}" />
                </div>
                <span class="min-w-5 text-right">{{ data.distribution[n-1] || 0 }}</span>
              </div>
            </div>
          </div>
          <div class="mt-5 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-base font-bold">{{ t('reviews.publicCount', data.public_count) }}</h3>
            <span class="inline-flex items-center gap-1 text-xs text-emerald-700 dark:text-emerald-300">
              <ShieldCheck class="size-4" aria-hidden="true" />{{ t('reviews.verifiedOnly') }}
            </span>
          </div>
          <div v-if="data.public_count" class="mt-3 flex flex-wrap gap-1.5">
            <button type="button" class="review-filter" :aria-pressed="!group && !low" @click="filter()">{{ t('reviews.all') }}</button>
            <button v-for="g in groups" :key="g" type="button" class="review-filter" :aria-pressed="group === g"
              @click="filter(group === g ? undefined : g, low)">{{ t('reviews.groups.' + g) }}</button>
            <button type="button" class="review-filter" :aria-pressed="low" @click="filter(group, !low)">
              {{ t('reviews.low', { n: data.low_rating }) }}
            </button>
          </div>
          <div class="divide-y" aria-live="polite" :aria-busy="busy">
            <article v-for="item in data.items" :key="item.id" class="py-5">
              <div class="flex items-center gap-2.5">
                <RebateAvatar :alias="item.alias" class="size-9" />
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-1 text-sm font-semibold">
                    {{ t('reviews.buyer', { alias: item.alias }) }}
                    <BadgeCheck class="size-4 text-emerald-700 dark:text-emerald-300" aria-hidden="true" />
                  </div>
                  <div class="flex flex-wrap gap-x-1 text-xs text-muted-foreground [overflow-wrap:anywhere]">
                    <span v-if="item.sku_label">{{ item.sku_label }} ·</span>
                    <time :datetime="item.created_at">{{ rebateRelativeTime(item.created_at, app.getServerTime(), locale) }}</time>
                  </div>
                </div>
                <ReviewStars :value="item.rating" class="text-sm" />
              </div>
              <ReviewContent class="mt-2 sm:ml-[46px]" :review="item" />
            </article>
            <p v-if="!busy && !failed && !data.items.length" class="py-8 text-center text-sm text-muted-foreground">
              {{ t(data.public_count ? 'reviews.noMatch' : 'reviews.ratingsOnly') }}
            </p>
          </div>
          <button v-if="busy || failed || page * 5 < data.total" type="button" :disabled="busy"
            class="inline-flex min-h-11 w-full items-center justify-center gap-1.5 rounded-xl bg-muted text-sm font-medium disabled:opacity-60"
            @click="load(failed ? retryPage : page + 1, true)">
            {{ t(busy ? 'reviews.loading' : failed ? 'reviews.retry' : 'reviews.more') }}
            <ChevronDown v-if="!busy && !failed" class="size-4" aria-hidden="true" />
          </button>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.review-filter { padding: 8px 13px; border-radius: 99px; font-size: 13px; background: var(--ui-bg-muted); }
.review-filter[aria-pressed=true] { color: var(--ui-bg-page); background: var(--ui-text-primary); font-weight: 600; }
:global(body:has(.review-drawer) :is(#tidio-chat, #tidio-chat-iframe, #tidio)) { display: none !important; }
</style>
