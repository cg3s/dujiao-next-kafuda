<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useHead } from '@unhead/vue'
import { ArrowLeft, ArrowRight, Ticket, UsersRound } from 'lucide-vue-next'
import { productAPI } from '@/api'
import { groupBuyAPI } from '@/api/groupBuy'
import { useGroupTime } from '@/composables/useGroupTime'
import { queryPage, usePageState } from '@/composables/usePageQuery'
import { useLocalized } from '@/composables/useProduct'
import { campaignTeams, parsePlazaId, publicSeat, type Group, type Offer } from '@/utils/groupBuy'
import { plazaLink, plazaPath, soloProductRoute } from '@/utils/groupBuyLink'
import PlazaTeams from './PlazaTeams.vue'
import PlazaHero from './PlazaHero.vue'
import PlazaProduct from './PlazaProduct.vue'
import PlazaRewards from './PlazaRewards.vue'

const props = defineProps<{ busy: boolean; error: string; preferredSku?: number }>()
const emit = defineEmits<{ pick: [item: Group, skuId?: number]; refresh: [] }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const { now, deadline } = useGroupTime()
// The parent keys this view by URL. Missing, malformed and unavailable campaigns have distinct fallbacks.
const route = useRoute()
const campaign = parsePlazaId(route.query.campaign)
const loading = ref(true)
const failed = ref(false)
const offers = shallowRef<Offer[]>([])
const publicEnabled = ref(false)
const groups = shallowRef<Group[]>([])
const selectedSku = ref<number>()
const finding = ref(false)
const findFailed = ref(false)
const more = ref(false)
const pageSize = 6
const page = ref(1)
usePageState({ page: queryPage(page) }, { onRestore: () => { if (canFind.value) void loadGroups(true) } })
let request = 0
let current = true
onBeforeUnmount(() => { current = false })

const active = computed(() => offers.value.filter(row => !row.ends_at || Date.parse(row.ends_at) > now.value))
const visible = computed(() => groups.value.filter(row => publicSeat(row, now.value, campaign || undefined)))
const available = computed(() => active.value.find(row => row.campaign_id === campaign))
// A public team has already reserved its payout. It may still accept members when new teams cannot open.
const listing = computed(() => campaignTeams(available.value, visible.value))
const offer = computed(() => campaign ? listing.value.offer : undefined)
const canFind = computed(() => publicEnabled.value && available.value?.allow_public !== false)
const inlineTeams = computed(() => !!available.value && canFind.value && !!selectedSku.value && !listing.value.mixed)
const empty = computed(() => !visible.value.length && (campaign !== undefined ? !available.value : !active.value.length))
const name = (row: Offer) => getLocalizedText(row.names) || row.name
const teamList = computed(() => ({
  teams: visible.value, detail: !!campaign, busy: props.busy, loading: finding.value,
  error: props.error || (findFailed.value ? t('groupBuy.failed') : ''), more: more.value,
}))

function pick(team: Group) {
  const preferred = available.value ? selectedSku.value : campaign ? props.preferredSku : undefined
  emit('pick', team, preferred && team.offer.sku_ids.includes(preferred) ? preferred : undefined)
}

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
  if ((!reset && finding.value) || campaign === null) return
  const id = ++request
  emit('refresh')
  finding.value = true
  findFailed.value = false
  const next = reset ? page.value : page.value + 1
  // Rehydrate the expanded list in one call, bounded by the public API limit.
  const fromStart = reset && next * pageSize <= 100
  try {
    const data = await groupBuyAPI.find({ campaign_id: campaign, page: fromStart ? 1 : next, page_size: fromStart ? next * pageSize : pageSize })
    if (!current || id !== request) return
    const result = new Map((reset ? [] : groups.value).map(item => [item.id, item]))
    for (const item of data.items || []) {
      if (publicSeat(item, now.value, campaign)) result.set(item.id, item)
    }
    groups.value = [...result.values()]
    page.value = next
    more.value = next * pageSize < data.total
  } catch {
    if (id === request) findFailed.value = true
  } finally {
    if (id === request) finding.value = false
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

// Never turn an arbitrary URL id into an invitation lookup. Restore only
// a public row in the selected campaign that can still accept members.
watch([() => route.query.group, loading, finding], ([id, pending, searching]) => {
  if (!current || pending || searching || props.busy || typeof id !== 'string') return
  const team = visible.value.find(item => item.id === id)
  if (team) emit('pick', team, props.preferredSku)
})

const title = computed(() => offer.value ? name(offer.value) + ' · ' + t('groupBuy.plaza') : t('groupBuy.plaza'))
useHead(() => ({
  title: title.value,
  link: [{ rel: 'canonical', href: plazaLink(campaign || undefined) }],
  meta: [
    { property: 'og:title', content: title.value },
    { property: 'og:url', content: plazaLink(campaign || undefined) },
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
        <RouterLink :to="campaign !== undefined ? plazaPath : '/products'" class="rounded-full bg-emerald-600 px-5 py-3 text-white hover:bg-emerald-700">
          {{ t(campaign !== undefined ? 'groupBuy.plans' : 'groupBuy.ordinary') }}
        </RouterLink>
        <button v-if="campaign !== null" type="button" class="min-h-11 hover:underline" @click="load">{{ t('groupBuy.refresh') }}</button>
      </div>
    </section>

    <template v-else>
      <PlazaHero :offer="offer" :campaign-id="campaign || undefined" :private-only="!!offer && !canFind" :join-only="!!campaign && !available" />
      <PlazaProduct v-if="available" :offer="available" :fetch-detail="fetchDetail" :preferred-sku="preferredSku" :busy="busy" detail
        @select-sku="selectedSku = $event">
        <template v-if="inlineTeams" #default="{ skuId }">
          <PlazaTeams v-bind="teamList" @pick="pick" @load="loadGroups">
            <RouterLink :to="soloProductRoute(available.product_slug, skuId)"
              class="inline-flex min-h-11 items-center rounded-full border px-5 text-sm font-semibold hover:bg-secondary">
              {{ t('groupBuy.ordinary') }}
            </RouterLink>
          </PlazaTeams>
        </template>
      </PlazaProduct>
      <template v-else>
        <p v-if="campaign" class="rounded-2xl bg-secondary p-4 text-sm">{{ t('groupBuy.joinOnly') }}</p>
        <section v-else-if="active.length" class="space-y-3">
          <h2 class="text-xl font-bold">{{ t('groupBuy.plans') }}</h2>
          <PlazaProduct v-for="row in active" :key="row.campaign_id" :offer="row" :fetch-detail="fetchDetail" />
        </section>
      </template>
      <PlazaTeams v-if="canFind && !inlineTeams && (visible.length || findFailed || more)" v-bind="teamList"
        class="rounded-3xl border bg-card px-5 py-3 sm:px-6" @pick="pick" @load="loadGroups" />

      <PlazaRewards :key="offer?.rule_version" :offer="offer" :join-only="!!campaign && !available" :ends="offer?.ends_at ? deadline(offer.ends_at) : ''" />
    </template>
  </div>
</template>
