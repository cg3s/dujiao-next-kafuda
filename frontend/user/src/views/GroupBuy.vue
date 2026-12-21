<template>
  <main class="mx-auto w-full max-w-5xl px-4 pb-[calc(6rem+env(safe-area-inset-bottom))] text-foreground"
    :class="fixedNav ? 'pt-24' : 'pt-6 sm:pt-10'">
    <div v-if="loading" role="status" class="h-72 rounded-3xl bg-secondary motion-safe:animate-pulse">
      <span class="sr-only">{{ t('common.loading') }}</span>
    </div>
    <section v-else-if="group && group.offer" class="overflow-hidden rounded-[26px] border bg-card shadow-sm">
      <div class="grid lg:grid-cols-2">
        <div class="relative isolate overflow-hidden bg-gradient-to-br from-indigo-600 via-indigo-700 to-slate-950 p-6 text-white sm:p-9">
          <div aria-hidden="true" class="absolute -right-24 -top-24 -z-10 size-72 rounded-full border-[38px] border-white/5 ring-[38px] ring-white/5" />
          <div class="flex items-center gap-3">
            <GroupFaces :count="group.count" :size="group.size" />
            <span class="text-sm font-medium">{{ t('groupBuy.progress', { count: group.count, size: group.size }) }}</span>
          </div>
          <p class="mt-8 font-semibold text-indigo-100">{{ getLocalizedText(group.offer.names) || group.offer.name }}</p>
          <h1 class="mt-2 break-words text-3xl font-bold leading-tight tracking-tight text-white sm:text-4xl">
            {{ getLocalizedText(product?.title) || group.offer.product_slug }}
          </h1>
          <div v-if="productLoading" class="mt-4 h-20 rounded-2xl bg-white/10 motion-safe:animate-pulse" />
          <div v-else-if="skus.length" class="mt-5 grid gap-2" role="group" :aria-label="t('groupBuy.plan')">
            <button v-for="sku in skus" :key="sku.id" type="button"
              class="flex min-h-12 flex-wrap items-center justify-between gap-2 rounded-2xl border px-4 py-3 text-left text-sm disabled:opacity-50"
              :class="sku.id === selectedSkuId ? 'border-white bg-indigo-100 text-indigo-950' : 'border-white/30 bg-white/5'"
              :aria-pressed="sku.id === selectedSkuId" :disabled="busy || !isSkuPurchasable(sku)" @click="selectSkuById(sku.id)">
              <span>{{ skuDisplayText(sku) }}{{ isDirect && skuButtonLabel(sku) !== skuDisplayText(sku) ? ' · ' + skuButtonLabel(sku) : '' }}</span>
              <strong class="tabular-nums">{{ formatPrice(skuPrice(sku), siteCurrency) }}</strong>
            </button>
          </div>
          <p v-else class="mt-4 text-sm">{{ t('groupBuy.unavailable') }}</p>
          <p class="mt-7 text-sm text-indigo-100">{{ t('groupBuy.ends', { date: deadline(group.expires_at) }) }}</p>
          <p v-if="joinable" class="mt-1 text-2xl font-semibold tabular-nums">{{ countdown(group.expires_at) }}</p>
        </div>
        <div class="space-y-5 p-6 sm:p-9">
          <h2 class="text-xl font-bold">{{ t('groupBuy.rewards') }}</h2>
          <GroupRules :offer="group.offer" />
          <p class="text-sm leading-relaxed text-muted-foreground">{{ t('groupBuy.cutoff') }}</p>
          <p v-if="!finding" class="text-sm leading-relaxed text-muted-foreground">{{ t('groupBuy.affiliate') }}</p>
          <p v-if="!joinable || !registrationAllowed" role="alert" class="rounded-xl bg-secondary p-3 text-sm">
            {{ t(!joinable ? 'groupBuy.unavailable' : 'groupBuy.registrationOff') }}
          </p>
          <p v-else-if="!auth.isAuthenticated && app.config?.invite_only_enabled" class="text-sm">{{ t('groupBuy.inviteCode') }}</p>
          <p v-if="error || purchaseWarning" role="alert" class="text-sm text-destructive">{{ error || purchaseWarning }}</p>
          <button v-if="joinable && registrationAllowed" type="button"
            class="inline-flex min-h-12 w-full items-center justify-center gap-2 rounded-full bg-indigo-600 px-5 py-3 font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            :disabled="readOnly || busy || productLoading || !selected || quantity !== 1 || !canPurchase" @click="join">
            {{ t(auth.isAuthenticated ? 'groupBuy.join' : 'groupBuy.register') }}<ArrowRight class="size-4" />
          </button>
          <div class="flex flex-wrap justify-center gap-x-5 text-sm font-medium">
            <RouterLink :to="ordinaryLink" class="inline-flex min-h-11 items-center hover:underline">{{ t('groupBuy.ordinary') }}</RouterLink>
            <button v-if="!auth.isAuthenticated && joinable" type="button" :disabled="busy" class="min-h-11 hover:underline" @click="authenticate(false)">{{ t('groupBuy.login') }}</button>
            <button v-if="finding" type="button" class="min-h-11 hover:underline" :disabled="busy" @click="back">{{ t(plaza ? 'groupBuy.plaza' : 'groupBuy.find') }}</button>
            <button v-if="error || !product" type="button" class="min-h-11 hover:underline" :disabled="busy" @click="retry">{{ t('groupBuy.refresh') }}</button>
          </div>
        </div>
      </div>
    </section>
    <GroupPlaza v-else-if="plaza" :key="route.fullPath" :busy="busy" :error="error" @pick="pick" @refresh="error = ''" />
    <section v-else-if="finding" class="space-y-5">
      <header class="flex flex-wrap items-center justify-between gap-4">
        <h1 class="text-3xl font-bold tracking-tight">{{ t('groupBuy.find') }}</h1>
        <button type="button" :disabled="!suggestion" class="inline-flex min-h-11 items-center gap-2 rounded-full bg-indigo-600 px-5 font-semibold text-white disabled:opacity-50" @click="pick(suggestion!)">
          <Sparkles class="size-4" />{{ t('groupBuy.match') }}
        </button>
      </header>
      <p class="text-sm text-muted-foreground">{{ t('groupBuy.publicNote') }}</p>
      <div class="flex flex-wrap items-center gap-3 text-sm">
        <select v-if="offers.length" v-model="filter" class="min-h-11 max-w-full rounded-xl border bg-card px-3" :aria-label="t('groupBuy.plan')">
          <option :value="0">{{ t('groupBuy.plans') }}</option>
          <option v-for="row in offers" :key="row.campaign_id" :value="row.campaign_id">{{ getLocalizedText(row.names) || row.name }}</option>
        </select>
        <label class="flex min-h-11 cursor-pointer items-center gap-2">
          <input v-model="ending" type="checkbox" class="size-4 accent-indigo-600" />{{ t('groupBuy.ending') }}
        </label>
        <button type="button" class="min-h-11 font-medium" @click="load">{{ t('groupBuy.refresh') }}</button>
      </div>
      <p v-if="error" class="text-sm text-destructive" role="alert">{{ error }}</p>
      <div v-if="visible.length" class="grid gap-4 sm:grid-cols-2">
        <article v-for="item in visible" :key="item.id" class="space-y-3 rounded-3xl border bg-card p-5 text-sm">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <GroupFaces :count="item.count" :size="item.size" />
            <span class="font-semibold tabular-nums text-indigo-700 dark:text-indigo-300">{{ t('groupBuy.left', { count: item.size - item.count }) }}</span>
          </div>
          <h2 class="text-lg font-bold">{{ getLocalizedText(item.offer.names) || item.offer.name }}</h2>
          <p>{{ t('groupBuy.memberReward', { reward: item.offer.tiers?.[0]?.member_reward || item.offer.member_reward }) }}</p>
          <p class="text-muted-foreground">{{ t('groupBuy.ends', { date: deadline(item.expires_at) }) }}</p>
          <button type="button" class="inline-flex min-h-11 items-center gap-2 font-semibold hover:underline" :disabled="busy" @click="pick(item)">
            {{ t('groupBuy.view') }}<ArrowRight class="size-4" />
          </button>
        </article>
      </div>
      <div v-else-if="!error" class="rounded-2xl bg-secondary p-6 text-center text-sm">
        <p>{{ t('groupBuy.noMatches') }}</p>
        <RouterLink v-if="showGroups" to="/me/group-buys" class="inline-flex min-h-11 items-center font-semibold hover:underline">
          {{ t('groupBuy.reminder') }}
        </RouterLink>
      </div>
      <div v-if="page > 1 || page * pageSize < total" class="flex items-center justify-center gap-6">
        <button type="button" class="min-h-11 disabled:opacity-40" :disabled="page === 1" @click="page--">{{ t('groupBuy.prev') }}</button>
        {{ page }}
        <button type="button" class="min-h-11 disabled:opacity-40" :disabled="page * pageSize >= total" @click="page++">{{ t('groupBuy.next') }}</button>
      </div>
      <RouterLink to="/products" class="inline-flex min-h-11 items-center text-sm font-semibold hover:underline">{{ t('groupBuy.ordinary') }}</RouterLink>
    </section>
    <section v-else class="space-y-4 rounded-3xl border bg-card p-8 text-center">
      <h1 class="text-xl font-semibold">{{ error || t('groupBuy.unavailable') }}</h1>
      <p class="text-sm text-muted-foreground">{{ t(readOnly ? 'memberView.readOnlyAction' : 'groupBuy.reopen') }}</p>
      <div class="flex flex-wrap justify-center gap-x-5">
        <button type="button" class="min-h-11 font-semibold" @click="load">{{ t('groupBuy.refresh') }}</button>
        <RouterLink v-if="showGroups" class="inline-flex min-h-11 items-center font-semibold" to="/me/group-buys">{{ t('groupBuy.mine') }}</RouterLink>
        <RouterLink class="inline-flex min-h-11 items-center font-semibold" to="/products">{{ t('groupBuy.ordinary') }}</RouterLink>
      </div>
    </section>
  </main>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Sparkles } from 'lucide-vue-next'
import { groupBuyAPI, type Selection } from '@/api/groupBuy'
import GroupFaces from '@/components/groupBuy/GroupFaces.vue'
import GroupRules from '@/components/groupBuy/GroupRules.vue'
import { useGroupTime } from '@/composables/useGroupTime'
import { useGroupEntry } from '@/composables/useGroupEntry'
import { useProductDetail } from '@/composables/useProductDetail'
import { useUserAuthStore } from '@/stores/userAuth'
import { useAppStore } from '@/stores/app'
import { canJoin, publicSeat, type Group, type Offer } from '@/utils/groupBuy'
import { getActiveTemplate } from '@/templates/registry'
import { takeInvitation, teamPath } from '@/utils/groupBuyLink'
import { rememberGroupAffiliate } from '@/utils/affiliate'
import { currentUserToken, isMemberView } from '@/utils/memberView'

const GroupPlaza = defineAsyncComponent(() => import('@/components/groupBuy/GroupPlaza.vue'))
const fixedNav = ['classic', 'atelier'].includes(getActiveTemplate())
const app = useAppStore()
const auth = useUserAuthStore()
const showGroups = useGroupEntry()
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { now, countdown, deadline } = useGroupTime()
const group = ref<Group>()
const items = ref<Group[]>([])
const offers = ref<Offer[]>([])
const pageSize = 12
const page = ref(1)
const total = ref(0)
const filter = ref(0)
const ending = ref(false)
const error = ref('')
const loading = ref(true)
const busy = ref(false)
const readOnly = isMemberView()
const plaza = computed(() => route.name === 'group-plaza')
const token = plaza.value ? '' : takeInvitation()
let selection: Selection = token ? { token } : {}
const finding = computed(() => plaza.value || (!token && route.query.find === '1'))
const registrationAllowed = computed(() => auth.isAuthenticated || app.config?.registration_enabled !== false)
const joinable = computed(() => !!group.value && canJoin(group.value, now.value))
const {
  product, activeSkus, selectedSkuId, isSkuPurchasable, selectSkuById, skuDisplayText, skuButtonLabel, isDirect,
  formatPrice, siteCurrency, getLocalizedText, buyWithGroup, quantity, purchaseWarning, canPurchase,
  loading: productLoading, loadProduct, getSkuComparablePriceCents,
} = useProductDetail({ slug: () => group.value?.offer.product_slug || '', manageSeo: false, manageAffiliate: false })

const skus = computed(() => activeSkus.value.filter((row: any) =>
  product.value?.id === group.value?.offer.product_id && group.value?.offer.sku_ids.includes(row.id)))
const selected = computed(() => skus.value.find((row: any) => row.id === selectedSkuId.value))
const skuPrice = (sku: any) => {
  const cents = getSkuComparablePriceCents(sku)
  return cents === null ? sku.price_amount : (cents / 100).toFixed(2)
}
watch(skus, rows => {
  if (selected.value || !rows.length) return
  const next = rows.find(isSkuPurchasable) || rows[0]
  if (next) selectSkuById(next.id)
}, { flush: 'post' })

const ordinaryLink = computed(() => ({
  path: '/products/' + encodeURIComponent(group.value?.offer.product_slug || ''),
  query: { sku: selected.value?.id },
}))
const visible = computed(() => {
  const open = items.value.filter(item => canJoin(item, now.value) && (!filter.value || item.offer.campaign_id === filter.value))
  return ending.value ? open.sort((a, b) => Date.parse(a.expires_at) - Date.parse(b.expires_at)) : open
})
const suggestion = computed(() => visible.value[0])
let seq = 0

async function load() {
  const request = ++seq
  // An empty resolve would read the invitation cookie. Browsing the plaza must never select a team.
  if (plaza.value) {
    selection = {}
    group.value = undefined
    error.value = ''
    loading.value = false
    return
  }
  if (route.name !== 'group-buy') return
  loading.value = true
  error.value = ''
  group.value = undefined
  items.value = []
  try {
    if (finding.value) {
      const selectedOffer = offers.value.find(row => row.campaign_id === filter.value)
      const [catalog, result] = await Promise.all([
        groupBuyAPI.offers(),
        groupBuyAPI.find({
          product_id: selectedOffer?.product_id || Number(route.query.product) || undefined,
          sku_id: Number(route.query.sku) || undefined,
          page: page.value, page_size: pageSize,
        }),
      ])
      if (request !== seq) return
      offers.value = (catalog.items || []).filter(row => row.allow_public)
      items.value = result.items || []
      total.value = result.total
      return
    }
    const resume = typeof route.query.resume === 'string' && /^[\w-]+$/.test(route.query.resume)
      && !token && auth.isAuthenticated ? route.query.resume : ''
    if (readOnly && !resume) return
    const data = resume ? await groupBuyAPI.get(resume) : await groupBuyAPI.resolve(selection)
    if (request === seq) group.value = data
  } catch {
    if (request === seq) error.value = t(finding.value ? 'groupBuy.failed' : 'groupBuy.unavailable')
  } finally { if (request === seq) loading.value = false }
}

async function pick(item: Group) {
  if (busy.value || !item?.id || (plaza.value && !publicSeat(item, app.getServerTime()))) return
  // Public listings include the same group details. Avoid resolving an invitation
  // via POST or reading the browser's normal shopper intent while viewing a member.
  if (readOnly) {
    group.value = item
    window.scrollTo(0, 0)
    return
  }
  const request = ++seq
  busy.value = true
  selection = { id: item.id }
  error.value = ''
  try {
    const next = await groupBuyAPI.resolve(selection)
    if (request !== seq) return
    if (next.id !== item.id || (plaza.value && !publicSeat(next, app.getServerTime(), item.offer.campaign_id))) {
      error.value = t('groupBuy.unavailable')
      return
    }
    group.value = next
    window.scrollTo(0, 0)
  } catch {
    if (request !== seq) return
    error.value = t('groupBuy.unavailable')
    items.value = items.value.filter(row => row.id !== item.id)
  } finally { busy.value = false }
}

function back() {
  selection = {}
  void load()
}

function retry() {
  if (finding.value && group.value) void pick(group.value)
  else void load()
  if (!product.value) void loadProduct()
}

async function authenticate(register: boolean) {
  if (readOnly || busy.value || !group.value || !joinable.value) return
  busy.value = true
  error.value = ''
  try {
    const resolved = await groupBuyAPI.resolve(selection, true)
    if (resolved.id !== group.value?.id || !canJoin(resolved, app.getServerTime())) {
      error.value = t('groupBuy.unavailable')
      return
    }
    await router.push({ path: register ? '/auth/register' : '/auth/login', query: { redirect: teamPath } })
  } catch { error.value = t('groupBuy.unavailable') }
  finally { busy.value = false }
}

async function join() {
  if (readOnly) return
  if (!auth.isAuthenticated) return authenticate(true)
  const current = group.value
  if (!current || !selected.value || busy.value || !joinable.value || quantity.value !== 1) return
  const user = auth.token
  const sku = selectedSkuId.value
  busy.value = true
  error.value = ''
  try {
    const result = await groupBuyAPI.accept(current.id)
    if (!auth.user?.id || auth.token !== user || user !== currentUserToken() || current !== group.value
        || !result.intent || !result.offer.sku_ids.includes(sku) || result.offer.product_id !== product.value?.id
        || sku !== selectedSkuId.value || !joinable.value) {
      error.value = t('groupBuy.notEligible')
      return
    }
    rememberGroupAffiliate(result.affiliate_code)
    buyWithGroup(result.intent)
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('groupBuy.notEligible')
  } finally { busy.value = false }
}

watch(filter, () => { page.value = 1 }, { flush: 'sync' })
watch([() => route.fullPath, () => auth.token, filter, page], load, { immediate: true })
</script>
