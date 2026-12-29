<template>
  <main class="mx-auto w-full max-w-5xl px-4 pb-[calc(6rem+env(safe-area-inset-bottom))] text-foreground"
    :class="fixedNav ? 'pt-24' : 'pt-6 sm:pt-10'">
    <div v-if="loading" role="status" class="h-72 rounded-3xl bg-secondary motion-safe:animate-pulse">
      <span class="sr-only">{{ t('common.loading') }}</span>
    </div>
    <section v-else-if="group && group.offer" class="overflow-hidden rounded-[26px] border bg-card shadow-sm">
      <div class="grid lg:grid-cols-2">
        <div class="relative isolate overflow-hidden bg-gradient-to-br from-emerald-700 via-emerald-900 to-slate-950 p-6 text-white sm:p-9">
          <div aria-hidden="true" class="absolute -right-24 -top-24 -z-10 size-72 rounded-full border-[38px] border-white/5 ring-[38px] ring-white/5" />
          <div class="flex items-center gap-3">
            <GroupFaces :count="group.count" :size="group.size" />
            <span class="text-sm font-medium">{{ t('groupBuy.progress', { count: group.count, size: group.size }) }}</span>
          </div>
          <p v-if="group.paid_count != null && group.delivered_count != null" class="mt-2 text-xs text-emerald-100">
            {{ t('groupBuy.verifiedProgress', { paid: group.paid_count, delivered: group.delivered_count }) }}
          </p>
          <p class="mt-8 font-semibold text-emerald-100">{{ getLocalizedText(group.offer.names) || group.offer.name }}</p>
          <h1 class="mt-2 break-words text-3xl font-bold leading-tight tracking-tight text-white sm:text-4xl">
            {{ getLocalizedText(product?.title) || group.offer.product_slug }}
          </h1>
          <div v-if="productLoading" class="mt-4 h-20 rounded-2xl bg-white/10 motion-safe:animate-pulse" />
          <div v-else-if="skus.length" class="mt-5 grid gap-2" role="group" :aria-label="t('groupBuy.plan')">
            <button v-for="sku in skus" :key="sku.id" type="button"
              class="flex min-h-12 flex-wrap items-center justify-between gap-2 rounded-2xl border px-4 py-3 text-left text-sm disabled:opacity-50"
              :class="sku.id === selectedSkuId ? 'border-white bg-emerald-50 text-emerald-950' : 'border-white/30 bg-white/5'"
              :aria-pressed="sku.id === selectedSkuId" :disabled="busy || !isSkuPurchasable(sku)" @click="chooseSku(sku.id)">
              <span>{{ skuDisplayText(sku) }}{{ isDirect && skuButtonLabel(sku) !== skuDisplayText(sku) ? ' · ' + skuButtonLabel(sku) : '' }}</span>
              <strong class="tabular-nums">{{ formatPrice(skuPrice(sku), siteCurrency) }}</strong>
            </button>
          </div>
          <p v-else class="mt-4 text-sm">{{ t('groupBuy.unavailable') }}</p>
          <p class="mt-7 text-sm text-emerald-100">{{ t('groupBuy.ends', { date: deadline(group.expires_at) }) }}</p>
          <p v-if="joinable" class="mt-1 text-2xl font-semibold tabular-nums">{{ countdown(group.expires_at) }}</p>
        </div>
        <div class="space-y-5 p-6 sm:p-9">
          <div>
            <h2 class="text-xl font-bold">{{ t('groupBuy.rewards') }}</h2>
            <p v-if="group.previous_rules" class="mt-1 text-sm text-muted-foreground">{{ t('groupBuy.previousRules') }}</p>
          </div>
          <GroupRules :offer="group.offer" />
          <p class="text-sm leading-relaxed text-muted-foreground">{{ t('groupBuy.cutoff') }}</p>
          <p v-if="!plaza" class="text-sm leading-relaxed text-muted-foreground">{{ t('groupBuy.affiliate') }}</p>
          <p v-if="!joinable || !registrationAllowed" role="alert" class="rounded-xl bg-secondary p-3 text-sm">
            {{ t(!joinable ? 'groupBuy.unavailable' : 'groupBuy.registrationOff') }}
          </p>
          <p v-else-if="!auth.isAuthenticated && app.config?.invite_only_enabled" class="text-sm">{{ t('groupBuy.inviteCode') }}</p>
          <p v-if="error || purchaseWarning" role="alert" class="text-sm text-destructive">{{ error || purchaseWarning }}</p>
          <div v-if="joinable && (registrationAllowed || showLogin)" class="grid gap-2" :class="{ 'sm:grid-cols-2': showLogin && registrationAllowed }">
            <button v-if="showLogin" type="button" :disabled="readOnly || busy" @click="authenticate(false)"
              class="min-h-12 rounded-full bg-emerald-600 px-4 py-3 font-semibold text-white hover:bg-emerald-700 disabled:opacity-50">
              {{ t('groupBuy.loginJoin') }}
            </button>
            <button v-if="registrationAllowed" type="button"
              class="inline-flex min-h-12 items-center justify-center gap-2 rounded-full px-4 py-3 font-semibold disabled:opacity-50"
              :class="showLogin ? 'border border-emerald-600 text-emerald-700 hover:bg-emerald-500/10 dark:text-emerald-300' : 'bg-emerald-600 text-white hover:bg-emerald-700'"
              :disabled="readOnly || busy || productLoading || !selected || quantity !== 1 || !canPurchase" @click="join">
              {{ t(auth.isAuthenticated ? 'groupBuy.join' : 'groupBuy.register') }}<ArrowRight v-if="!showLogin" class="size-4" />
            </button>
          </div>
          <div class="flex flex-wrap justify-center gap-x-5 text-sm font-medium">
            <RouterLink :to="soloProductRoute(group.offer.product_slug, selected?.id)" class="inline-flex min-h-11 items-center hover:underline">{{ t('groupBuy.ordinary') }}</RouterLink>
            <button v-if="!auth.isAuthenticated && joinable && !showLogin" type="button" :disabled="busy" class="min-h-11 hover:underline" @click="authenticate(false)">{{ t('groupBuy.login') }}</button>
            <button v-if="plaza" type="button" class="min-h-11 hover:underline" :disabled="busy" @click="back">{{ t('groupBuy.backToTeams') }}</button>
            <button v-if="error || !product" type="button" class="min-h-11 hover:underline" :disabled="busy" @click="retry">{{ t('groupBuy.refresh') }}</button>
          </div>
        </div>
      </div>
    </section>
    <GroupPlaza v-else-if="plaza" :key="JSON.stringify(route.query.campaign)" :busy="busy" :error="error" :preferred-sku="preferredSku"
      @pick="pick" @refresh="error = ''" />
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
import { computed, defineAsyncComponent, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight } from 'lucide-vue-next'
import { groupBuyAPI, type Selection } from '@/api/groupBuy'
import GroupFaces from '@/components/groupBuy/GroupFaces.vue'
import GroupRules from '@/components/groupBuy/GroupRules.vue'
import { useGroupTime } from '@/composables/useGroupTime'
import { useGroupEntry } from '@/composables/useGroupEntry'
import { usePageQuery } from '@/composables/usePageQuery'
import { useProductDetail } from '@/composables/useProductDetail'
import { useUserAuthStore } from '@/stores/userAuth'
import { useAppStore } from '@/stores/app'
import { canJoin, parsePlazaId, publicSeat, type Group } from '@/utils/groupBuy'
import { getActiveTemplate } from '@/templates/registry'
import { campaignRoute, plazaPath, soloProductRoute, takeInvitation, teamPath } from '@/utils/groupBuyLink'
import { rememberGroupAffiliate } from '@/utils/affiliate'
import { currentUserToken, isMemberView } from '@/utils/memberView'

const GroupPlaza = defineAsyncComponent(() => import('@/components/groupBuy/GroupPlaza.vue'))
const fixedNav = ['classic', 'atelier'].includes(getActiveTemplate())
const app = useAppStore()
const auth = useUserAuthStore()
const { visible: showGroups } = useGroupEntry()
const route = useRoute()
const patchQuery = usePageQuery()
const router = useRouter()
const { t } = useI18n()
const { now, countdown, deadline } = useGroupTime()
const group = ref<Group>()
const preferredSku = ref<number>()
const error = ref('')
const loading = ref(true)
const busy = ref(false)
const readOnly = isMemberView()
const plaza = computed(() => route.name === 'group-plaza')
const token = plaza.value ? '' : takeInvitation()
let selection: Selection = token ? { token } : {}
const registrationAllowed = computed(() => auth.isAuthenticated || app.config?.registration_enabled !== false)
const showLogin = computed(() => !auth.isAuthenticated && (group.value?.offer.allow_existing_unpaid || group.value?.offer.allow_existing_paid))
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
function chooseSku(id: number) {
  selectSkuById(id)
  patchQuery({ sku: String(id) })
}
watch([skus, preferredSku], ([rows]) => {
  if (!rows.length) return
  const preferred = rows.find((row: any) => row.id === preferredSku.value && isSkuPurchasable(row))
  const next = preferred || selected.value || rows.find(isSkuPurchasable) || rows[0]
  if (next) selectSkuById(next.id)
}, { flush: 'post' })

// Old product links used a product/SKU pair. Never forward an invitation or resolve the shopper's cookie here.
async function legacyPlazaTarget() {
  const product = parsePlazaId(route.query.product)
  const sku = parsePlazaId(route.query.sku)
  if (!product || !sku) return plazaPath
  const catalog = await groupBuyAPI.offers(product, sku)
  if (!catalog.enabled) return plazaPath
  let offer = catalog.items?.find(row => row.product_id === product && row.sku_ids.includes(sku))
  if (!offer && catalog.public_enabled) {
    // Existing teams can still have seats when the budget for starting new teams is exhausted.
    const result = await groupBuyAPI.find({ product_id: product, sku_id: sku, page: 1, page_size: 1 })
    const team = result.items?.[0]
    if (team && publicSeat(team, app.getServerTime()) && team.offer.product_id === product && team.offer.sku_ids.includes(sku)) {
      offer = team.offer
    }
  }
  return offer ? campaignRoute(offer.campaign_id, sku) : plazaPath
}

let seq = 0
onBeforeUnmount(() => { seq++ })

async function load() {
  const request = ++seq
  preferredSku.value = parsePlazaId(route.query.sku) || undefined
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
  try {
    if (!token && route.query.find === '1') {
      const target = await legacyPlazaTarget().catch(() => plazaPath)
      if (request === seq) await router.replace(target)
      return
    }
    const resume = typeof route.query.resume === 'string' && /^[\w-]+$/.test(route.query.resume)
      && !token && auth.isAuthenticated ? route.query.resume : ''
    if (readOnly && !resume) return
    const data = resume ? await groupBuyAPI.get(resume) : await groupBuyAPI.resolve(selection)
    if (request === seq) group.value = data
  } catch {
    if (request === seq) error.value = t('groupBuy.unavailable')
  } finally { if (request === seq) loading.value = false }
}

async function pick(item: Group, skuId?: number) {
  if (busy.value || !publicSeat(item, app.getServerTime())) return
  preferredSku.value = skuId
  const open = (value: Group) => {
    group.value = value
    if (route.query.group !== value.id) {
      patchQuery({ group: value.id, sku: skuId ? String(skuId) : undefined, y: undefined }, true)
      window.scrollTo(0, 0)
    }
  }
  // Public listings include the same group details. Avoid resolving an invitation
  // via POST or reading the browser's normal shopper intent while viewing a member.
  if (readOnly) {
    open(item)
    return
  }
  const request = ++seq
  busy.value = true
  selection = { id: item.id }
  error.value = ''
  try {
    const next = await groupBuyAPI.resolve(selection)
    if (request !== seq) return
    if (next.id !== item.id || !publicSeat(next, app.getServerTime(), item.offer.campaign_id)) {
      error.value = t('groupBuy.unavailable')
      return
    }
    open(next)
  } catch {
    if (request !== seq) return
    error.value = t('groupBuy.unavailable')
  } finally { busy.value = false }
}

function back() {
  if (selected.value) preferredSku.value = selected.value.id
  patchQuery({ group: undefined, sku: preferredSku.value?.toString(), y: undefined })
  selection = {}
  group.value = undefined
  error.value = ''
}

function retry() {
  if (plaza.value && group.value) void pick(group.value, selected.value?.id)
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
    if (resolved.offer.rule_version !== group.value.offer.rule_version) {
      group.value = resolved
      error.value = t('groupBuy.rulesChanged')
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
    const result = await groupBuyAPI.accept(current.id, selection, current.offer.rule_version)
    if (result.offer.rule_version !== current.offer.rule_version) {
      error.value = t('groupBuy.rulesChanged')
      return
    }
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

watch(() => route.query.sku, value => { preferredSku.value = parsePlazaId(value) || undefined })
watch(() => route.query.group, id => {
  if (plaza.value && group.value?.id !== id) void load()
})
watch([() => route.path, () => route.query.campaign, () => route.query.find,
  () => route.query.resume, () => auth.token], load, { immediate: true })
</script>
