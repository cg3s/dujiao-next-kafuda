<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useHead } from '@unhead/vue'
import { ArrowLeft, ArrowRight, Clock3, RefreshCw, Ticket, UsersRound } from 'lucide-vue-next'
import { productAPI } from '@/api'
import { groupBuyAPI } from '@/api/groupBuy'
import { useGroupTime } from '@/composables/useGroupTime'
import { useLocalized } from '@/composables/useProduct'
import { maxReward, plazaCampaign, publicSeat, type Group, type Offer } from '@/utils/groupBuy'
import { plazaLink, plazaPath } from '@/utils/groupBuyLink'
import GroupFaces from './GroupFaces.vue'
import PlazaHero from './PlazaHero.vue'
import PlazaProduct from './PlazaProduct.vue'
import PlazaRewards from './PlazaRewards.vue'

defineProps<{ busy: boolean; error: string }>()
const emit = defineEmits<{ pick: [item: Group]; refresh: [] }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const { now, countdown, deadline } = useGroupTime()
// The parent keys this view by URL. Missing, malformed and unavailable campaigns have distinct fallbacks.
const campaign = plazaCampaign(useRoute().query.campaign)
const loading = ref(true)
const failed = ref(false)
const offers = shallowRef<Offer[]>([])
const publicEnabled = ref(false)
const groups = shallowRef<Group[]>([])
const finding = ref(false)
const findFailed = ref(false)
const more = ref(false)
const pageSize = 6
let page = 0
let current = true
onBeforeUnmount(() => { current = false })

const active = computed(() => offers.value.filter(row => !row.ends_at || Date.parse(row.ends_at) > now.value))
const visible = computed(() => groups.value.filter(row => publicSeat(row, now.value, campaign || undefined)))
const available = computed(() => active.value.find(row => row.campaign_id === campaign))
// A public team has already reserved its payout. It may still accept members when new teams cannot open.
const offer = computed(() => campaign ? available.value || visible.value[0]?.offer : undefined)
const canFind = computed(() => publicEnabled.value && (!campaign || offer.value?.allow_public))
const empty = computed(() => campaign !== undefined ? !offer.value : !active.value.length && !visible.value.length)
const name = (row: Offer) => getLocalizedText(row.names) || row.name

const products = new Map<string, Promise<any>>()
function fetchDetail(slug: string) {
  let request = products.get(slug)
  if (!request) {
    request = productAPI.detail(encodeURIComponent(slug)).then(response => response.data.data || null)
    products.set(slug, request)
  }
  return request
}

async function loadGroups(reset = false) {
  if (finding.value || campaign === null) return
  emit('refresh')
  finding.value = true
  findFailed.value = false
  const next = reset ? 1 : page + 1
  try {
    const data = await groupBuyAPI.find({ campaign_id: campaign, page: next, page_size: pageSize })
    if (!current) return
    const result = new Map((reset ? [] : groups.value).map(item => [item.id, item]))
    for (const item of data.items || []) {
      if (publicSeat(item, now.value, campaign)) result.set(item.id, item)
    }
    groups.value = [...result.values()]
    page = next
    more.value = page * pageSize < data.total
  } catch {
    findFailed.value = true
  } finally {
    finding.value = false
  }
}

async function load() {
  failed.value = false
  findFailed.value = false
  groups.value = []
  offers.value = []
  publicEnabled.value = false
  loading.value = true
  products.clear()
  try {
    if (campaign === null) return
    const catalog = await groupBuyAPI.offers()
    if (!current || !catalog.enabled) return
    offers.value = catalog.items || []
    publicEnabled.value = catalog.public_enabled
    if (publicEnabled.value && available.value?.allow_public !== false) await loadGroups(true)
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
void load()

const title = computed(() => offer.value ? name(offer.value) + ' · ' + t('groupBuy.plaza') : t('groupBuy.plaza'))
useHead(() => ({
  title: title.value,
  link: [{ rel: 'canonical', href: plazaLink(offer.value?.campaign_id) }],
  meta: [
    { property: 'og:title', content: title.value },
    { property: 'og:url', content: plazaLink(offer.value?.campaign_id) },
    { name: 'description', content: t('groupBuy.intro') },
  ],
}))
</script>

<template>
  <div class="space-y-5 sm:space-y-6">
    <nav class="flex flex-wrap items-center justify-between gap-2" :aria-label="t('groupBuy.plaza')">
      <RouterLink v-if="campaign !== undefined" :to="plazaPath" class="inline-flex min-h-11 items-center gap-2 font-semibold hover:underline">
        <ArrowLeft class="size-4" />{{ t('groupBuy.plaza') }}
      </RouterLink>
      <span v-else class="inline-flex items-center gap-2 text-xl font-bold"><UsersRound class="size-5" />{{ t('groupBuy.plaza') }}</span>
      <RouterLink to="/me/group-buys" class="inline-flex min-h-11 items-center gap-1 text-sm font-medium hover:underline">
        {{ t('groupBuy.mine') }}<ArrowRight class="size-4" />
      </RouterLink>
    </nav>

    <div v-if="loading" role="status" class="h-72 rounded-3xl bg-secondary motion-safe:animate-pulse">
      <span class="sr-only">{{ t('common.loading') }}</span>
    </div>
    <section v-else-if="failed || empty" class="rounded-3xl border bg-card px-6 py-16 text-center">
      <Ticket class="mx-auto mb-4 size-10 text-muted-foreground" />
      <h1 role="status" class="text-lg font-bold">
        {{ t(failed || findFailed ? 'groupBuy.failed' : campaign !== undefined ? 'groupBuy.ended' : 'groupBuy.noOffers') }}
      </h1>
      <div class="mt-5 flex flex-wrap items-center justify-center gap-5 text-sm font-semibold">
        <RouterLink :to="campaign !== undefined ? plazaPath : '/products'" class="rounded-full bg-indigo-600 px-5 py-3 text-white">
          {{ t(campaign !== undefined ? 'groupBuy.plans' : 'groupBuy.ordinary') }}
        </RouterLink>
        <button v-if="campaign !== null" type="button" class="min-h-11 hover:underline" @click="load">{{ t('groupBuy.refresh') }}</button>
      </div>
    </section>

    <template v-else>
      <PlazaHero :offer="offer" :private-only="!!offer && !canFind" :join-only="!!offer && !available" />
      <PlazaProduct v-if="available" :offer="available" :fetch-detail="fetchDetail" detail />
      <p v-else-if="offer" class="rounded-2xl bg-secondary p-4 text-sm">{{ t('groupBuy.joinOnly') }}</p>

      <section v-else-if="active.length" class="space-y-3">
        <h2 class="text-xl font-bold">{{ t('groupBuy.plans') }}</h2>
        <PlazaProduct v-for="row in active" :key="row.campaign_id" :offer="row" :fetch-detail="fetchDetail" />
      </section>

      <section v-if="canFind && (offer || visible.length || findFailed || more)" class="rounded-3xl border bg-card px-5 pb-4 pt-3 sm:px-6">
        <div class="flex items-center justify-between gap-3">
          <h2 class="inline-flex items-center gap-2 text-lg font-bold">
            <span class="size-2.5 rounded-full bg-emerald-500 ring-4 ring-emerald-500/15" />{{ t('groupBuy.recruiting') }}
          </h2>
          <button type="button" class="inline-flex min-h-11 items-center gap-1.5 text-sm hover:underline" :disabled="finding || busy" @click="loadGroups(true)">
            <RefreshCw class="size-3.5" :class="{ 'motion-safe:animate-spin': finding }" />{{ t('groupBuy.refresh') }}
          </button>
        </div>
        <p v-if="error || findFailed" role="alert" class="py-2 text-sm text-destructive">{{ error || t('groupBuy.failed') }}</p>
        <p v-else-if="!visible.length" class="py-2 text-sm text-muted-foreground">{{ t('groupBuy.noMatches') }}</p>
        <div v-else class="divide-y">
          <article v-for="item in visible" :key="item.id" class="flex flex-wrap items-center gap-x-5 gap-y-3 py-4">
            <GroupFaces :count="item.count" :size="item.size" />
            <div class="min-w-0 flex-1" :class="offer ? 'basis-24' : 'basis-36'">
              <RouterLink v-if="!offer" :to="{ path: plazaPath, query: { campaign: item.offer.campaign_id } }"
                class="mb-1 block break-words font-bold hover:underline">{{ name(item.offer) }}</RouterLink>
              <strong class="text-sm">{{ t('groupBuy.left', { count: item.size - item.count }) }}</strong>
              <time :datetime="item.expires_at" :title="deadline(item.expires_at)" class="mt-1 flex items-center gap-1.5 text-xs tabular-nums text-muted-foreground">
                <Clock3 class="size-3.5" />{{ t('groupBuy.remaining', { time: countdown(item.expires_at) }) }}
              </time>
            </div>
            <div class="flex w-full flex-wrap items-center justify-between gap-3 sm:w-auto sm:gap-5">
              <span class="text-sm font-semibold text-emerald-700 dark:text-emerald-400">
                {{ t('groupBuy.maxMember', { amount: maxReward(item.offer, 'member') }) }}
              </span>
              <button type="button" :disabled="busy || finding" class="min-h-11 rounded-full bg-indigo-600 px-5 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50" @click="emit('pick', item)">
                {{ t('groupBuy.joinNew') }}
              </button>
            </div>
          </article>
        </div>
        <button v-if="more" type="button" :disabled="busy || finding" class="mx-auto block min-h-11 text-sm font-semibold hover:underline" @click="loadGroups()">
          {{ t('groupBuy.loadMore') }}
        </button>
        <p v-if="visible.length" class="text-xs leading-relaxed text-muted-foreground">{{ t('groupBuy.publicNote') }}</p>
      </section>

      <PlazaRewards :offer="offer" :join-only="!!offer && !available" :ends="offer?.ends_at ? deadline(offer.ends_at) : ''" />
    </template>
  </div>
</template>
