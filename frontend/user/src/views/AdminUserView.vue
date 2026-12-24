<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDownToLine, CreditCard, History, LayoutDashboard, RefreshCw, ShieldCheck, ShoppingBag, Ticket, Wallet, X } from 'lucide-vue-next'
import { memberViewClient, type MemberRecords, type MemberView, type Section } from '../api/adminUserView'
import { ApiRequestError } from '../api/client'
import { memberLevelAPI } from '../api/product'
import type { PublicMemberLevel } from '../api'
import StatCard from '../components/shared/StatCard.vue'
import GroupOrderBadge from '../components/groupBuy/GroupOrderBadge.vue'
import WalletTransactionList from '../components/wallet/WalletTransactionList.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useLocalized } from '../composables/useProduct'
import { useAppStore } from '../stores/app'
import { orderStatusLabel, orderStatusVariant } from '../utils/status'

const props = defineProps<{ userId: string }>()
const { t, te } = useI18n()
const app = useAppStore()
const { formatPrice, getLocalizedText, siteCurrency } = useLocalized()
const session = memberViewClient(props.userId)
const member = shallowRef<MemberView>()
const level = shallowRef<PublicMemberLevel>()
const tab = ref<'overview' | Section>('overview')
const results = shallowRef<MemberRecords>()
const totalOrders = ref<number>()
const busy = ref(false)
const viewError = ref('')
const listError = ref('')
let request = 0

const tabs = computed(() => [
  { id: 'overview', title: t('personalCenter.tabs.overview'), icon: LayoutDashboard },
  { id: 'orders', title: t('personalCenter.tabs.orders'), icon: ShoppingBag },
  { id: 'wallet', title: t('personalCenter.tabs.wallet'), icon: Wallet },
  { id: 'payments', title: t('adminUserView.payments'), icon: CreditCard },
  { id: 'coupons', title: t('adminUserView.coupons'), icon: Ticket },
  { id: 'logins', title: t('personalCenter.security.loginLogsTitle'), icon: History },
] as const)
const title = computed(() => tab.value === 'overview'
  ? t('personalCenter.overview.recentOrdersTitle')
  : tabs.value.find(v => v.id === tab.value)?.title)
const name = computed(() => member.value?.display_name || member.value?.email || '#' + props.userId)
const date = (value?: string) => value ? new Date(value).toLocaleString() : '—'
const translated = (prefix: string, code: string) => te(prefix + code) ? t(prefix + code) : code
const info = computed(() => {
  const u = member.value
  if (!u) return []
  const company = u.enterprise
  const enterprise = company
    ? [
        getLocalizedText(company.enterprise_name),
        translated('personalCenter.enterprise.status.', company.status),
        company.work_email_masked,
      ].filter(Boolean).join(' · ')
    : t('personalCenter.enterprise.status.unverified')
  const levelName = getLocalizedText(level.value?.name)
    || (u.member_level_id ? '#' + u.member_level_id : t('personalCenter.memberLevel.defaultLevel'))
  return [
    [t('adminUserView.joined'), date(u.created_at)],
    [t('adminUserView.lastLogin'), date(u.last_login_at)],
    [t('personalCenter.memberLevel.currentLevel'), levelName],
    [t('adminUserView.twoFactor'), u.totp_enabled_at ? t('adminUserView.on') : t('adminUserView.off')],
    [t('personalCenter.tabs.enterprise'), enterprise],
  ]
})

function clear(reason: string) {
  request++
  member.value = undefined
  level.value = undefined
  results.value = undefined
  totalOrders.value = undefined
  listError.value = ''
  busy.value = false
  viewError.value = reason
}

function checkSession() {
  if (!session?.current()) clear('expired')
}

function onStorage(event: StorageEvent) {
  if (!event.key || event.key === 'admin_token') checkSession()
}

function closeView() {
  clear('closed')
  window.close()
}

async function load(next: typeof tab.value, page = 1, reload = false) {
  if (!session?.current()) return clear('expired')
  const seq = ++request
  const valid = () => seq === request && session.current()
  tab.value = next
  busy.value = true
  results.value = undefined
  listError.value = ''
  viewError.value = ''
  try {
    if (reload || !member.value) {
      member.value = undefined
      totalOrders.value = undefined
      level.value = undefined
      const profile = await session.profile()
      if (!valid()) return
      member.value = profile
      if (profile.member_level_id) {
        void memberLevelAPI.list().then(res => {
          if (member.value === profile && session.current()) {
            level.value = res.data.data?.find((l: PublicMemberLevel) => l.id === profile.member_level_id)
          }
        }).catch(() => {})
      }
    }
    const records = await session.records(next === 'overview' ? 'orders' : next, page)
    if (!valid()) return
    results.value = records
    if (records.section === 'orders') totalOrders.value = records.total
  } catch (e) {
    if (seq !== request) return
    const status = e instanceof ApiRequestError ? e.status : undefined
    if (status === 401 || !session.current()) return clear('expired')
    const reason = status === 403 ? 'forbidden' : status === 404 ? 'missing' : 'failed'
    if (member.value) listError.value = reason
    else clear(reason)
  } finally {
    if (seq === request) {
      busy.value = false
      checkSession()
    }
  }
}

onMounted(() => {
  window.addEventListener('storage', onStorage)
  window.addEventListener('pageshow', checkSession)
  window.addEventListener('focus', checkSession)
  void load('overview')
})
onBeforeUnmount(() => {
  clear('closed')
  window.removeEventListener('storage', onStorage)
  window.removeEventListener('pageshow', checkSession)
  window.removeEventListener('focus', checkSession)
})
</script>

<template>
  <main class="mx-auto w-full max-w-6xl space-y-5 px-4 py-6 text-foreground lg:py-10">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <strong class="text-lg tracking-tight">{{ app.config?.brand?.site_name || t('common.siteName') }}</strong>
        <Badge variant="info" class="gap-1.5 rounded-full"><ShieldCheck class="size-4" />{{ t('adminUserView.readOnly') }}</Badge>
      </div>
      <div class="flex gap-2">
        <Button v-if="session?.current() && viewError !== 'closed'" size="sm" variant="outline" :disabled="busy" @click="load(tab, 1, true)">
          <RefreshCw class="size-4" />{{ t('orders.filters.refresh') }}
        </Button>
        <Button v-if="viewError !== 'closed'" size="sm" variant="outline" @click="closeView"><X class="size-4" />{{ t('adminUserView.exit') }}</Button>
      </div>
    </header>
    <p v-if="viewError" class="rounded-2xl border bg-card p-6" role="alert">{{ t('adminUserView.' + viewError) }}</p>
    <p v-else-if="!member" role="status" class="text-muted-foreground">{{ t('common.loading') }}</p>
    <template v-else>
      <section class="theme-float flex flex-wrap items-center justify-between gap-5 rounded-[24px] border bg-card p-5 md:p-7">
        <div class="flex min-w-0 items-center gap-4">
          <span class="grid size-14 shrink-0 place-items-center rounded-full bg-foreground text-xl font-bold text-background">{{ name.slice(0, 1).toUpperCase() }}</span>
          <div class="min-w-0">
            <p class="text-xs text-muted-foreground">{{ t('personalCenter.title') }} · #{{ member.id }}</p>
            <h1 class="break-all text-xl font-bold tracking-tight md:text-2xl">{{ name }}</h1>
            <p v-if="member.display_name" class="break-all text-sm text-muted-foreground">{{ member.email }}</p>
          </div>
        </div>
        <div class="flex flex-wrap gap-2">
          <Badge :variant="member.status === 'active' ? 'success' : 'warning'">{{ member.status === 'active' ? t('adminUserView.active') : t('adminUserView.inactive') }}</Badge>
          <Badge :variant="member.email_verified_at ? 'success' : 'warning'">{{ t(member.email_verified_at ? 'personalCenter.overview.emailVerified' : 'personalCenter.overview.emailUnverified') }}</Badge>
        </div>
      </section>
      <div class="grid gap-5 lg:grid-cols-[205px_minmax(0,1fr)]">
        <nav class="flex flex-wrap gap-1 self-start rounded-2xl border bg-card p-2 lg:flex-col" :aria-label="t('personalCenter.title')">
          <button v-for="item in tabs" :key="item.id" class="inline-flex items-center gap-2 rounded-xl px-3 py-2.5 text-sm font-semibold"
            :class="tab === item.id ? 'bg-foreground text-background' : 'text-muted-foreground hover:bg-secondary'"
            :aria-current="tab === item.id ? 'page' : undefined" @click="load(item.id)">
            <component :is="item.icon" class="size-4" />{{ item.title }}
          </button>
        </nav>
        <section class="min-w-0 space-y-5">
          <template v-if="tab === 'overview'">
            <div class="totals grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
              <StatCard :label="t('personalCenter.tabs.orders')" :value="totalOrders ?? '—'" :icon="ShoppingBag" tone="info" />
              <StatCard :label="`${t('personalCenter.wallet.balanceLabel')} · ${siteCurrency}`"
                :value="formatPrice(member.wallet_balance, '')" :icon="Wallet" tone="success" />
              <StatCard :label="`${t('personalCenter.memberLevel.rechargeProgress')} · ${siteCurrency}`"
                :value="formatPrice(member.total_recharged, '')" :icon="ArrowDownToLine" />
              <StatCard :label="`${t('personalCenter.memberLevel.spendProgress')} · ${siteCurrency}`"
                :value="formatPrice(member.total_spent, '')" :icon="CreditCard" tone="warning" />
            </div>
            <div class="panel">
              <h2>{{ t('personalCenter.overview.accountLabel') }}</h2>
              <dl class="mt-4 grid gap-4 text-sm sm:grid-cols-2">
                <div v-for="[label, value] in info" :key="label" class="last:sm:col-span-2">
                  <dt class="text-xs text-muted-foreground">{{ label }}</dt>
                  <dd class="mt-1 break-words font-medium">{{ value }}</dd>
                </div>
              </dl>
            </div>
          </template>
          <p v-if="listError" role="alert" class="panel">{{ t('adminUserView.' + listError) }}</p>
          <p v-else-if="busy" class="panel" role="status">{{ t('common.loading') }}</p>
          <WalletTransactionList v-else-if="results?.section === 'wallet'" :loading="false" :transactions="results.rows"
            :current-page="results.page" :total-pages="results.pages" @refresh="load('wallet')" @change-page="load('wallet', $event)" />
          <div v-else-if="results" class="panel">
            <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
              <h2>{{ title }}</h2>
              <Button v-if="tab === 'overview'" size="sm" variant="outline" @click="load('orders')">{{ t('personalCenter.overview.viewAllOrders') }}</Button>
            </div>
            <p v-if="!results.rows.length" class="py-5 text-center text-sm text-muted-foreground">{{ t('common.noContent') }}</p>
            <template v-else-if="results.section === 'orders'">
              <details v-for="order in results.rows.slice(0, tab === 'overview' ? 3 : undefined)" :key="order.id" class="entry">
                <summary class="cursor-pointer">
                  <span class="font-mono text-sm">{{ order.order_no }}</span>
                  <span v-if="order.group_buy_role" class="ml-2 inline-block"><GroupOrderBadge :role="order.group_buy_role" /></span>
                  <span class="mx-2 inline-block"><Badge :variant="orderStatusVariant(order.status)">{{ orderStatusLabel(t, order.status) }}</Badge></span>
                  <b class="inline-block">{{ formatPrice(order.total_amount, order.currency) }}</b>
                  <small>{{ date(order.created_at) }}</small>
                </summary>
                <div v-for="(item, i) in order.items" :key="i" class="mt-3 flex flex-wrap justify-between gap-2 text-sm">
                  <span>{{ getLocalizedText(item.title) }} × {{ item.quantity }}</span>
                  <span>{{ formatPrice(item.total_price, order.currency) }}</span>
                </div>
                <a class="mt-3 inline-flex text-sm font-medium underline underline-offset-4" :href="`/orders/${encodeURIComponent(order.order_no)}?admin_assist=1`" target="_blank" rel="noopener noreferrer">{{ t('orders.viewDetails') }} ↗</a>
              </details>
            </template>
            <template v-else-if="results.section === 'payments'">
              <div v-for="p in results.rows" :key="p.id" class="entry">
                <div class="line">
                  <span><template v-if="p.channel_name">{{ p.channel_name }} · </template>{{ translated('payment.status.', p.status) }}</span>
                  <b>{{ formatPrice(p.amount, p.currency) }}</b>
                </div>
                <small>{{ p.order_no || p.recharge_no || '#' + p.id }} · {{ date(p.created_at) }}</small>
              </div>
            </template>
            <template v-else-if="results.section === 'coupons'">
              <div v-for="c in results.rows" :key="c.id" class="entry">
                <div class="line"><span>{{ c.coupon_code || '—' }}</span><b>−{{ formatPrice(c.discount_amount) }}</b></div>
                <small>{{ date(c.created_at) }} <span v-if="c.order_id"> · {{ t('adminUserView.orderID') }} #{{ c.order_id }}</span></small>
              </div>
            </template>
            <template v-else-if="results.section === 'logins'">
              <div v-for="log in results.rows" :key="log.id" class="entry">
                <div class="line">
                  <span>{{ date(log.created_at) }}</span>
                  <Badge :variant="log.status === 'success' ? 'success' : 'warning'">
                    {{ translated('personalCenter.security.loginLogsStatusMap.', log.status) }}
                  </Badge>
                </div>
                <small>{{ log.client_ip }}<template v-if="log.login_source"> · {{ log.login_source }}</template></small>
              </div>
            </template>
            <div v-if="tab !== 'overview' && results.pages > 1" class="mt-4 flex flex-wrap items-center justify-center gap-3">
              <Button variant="outline" size="sm" :disabled="results.page <= 1" @click="load(tab, results.page - 1)">{{ t('orders.prevPage') }}</Button>
              <span class="text-sm">{{ t('orders.pageInfo', { page: results.page, total: results.pages }) }}</span>
              <Button variant="outline" size="sm" :disabled="results.page >= results.pages" @click="load(tab, results.page + 1)">{{ t('orders.nextPage') }}</Button>
            </div>
          </div>
        </section>
      </div>
    </template>
  </main>
</template>

<style scoped>
.totals :deep(.truncate) { white-space: normal; overflow-wrap: anywhere; }
.panel {
  border: 1px solid var(--ui-border);
  background: var(--ui-bg-elevated);
  padding: clamp(16px, 3vw, 26px);
  border-radius: 22px;
  overflow-wrap: anywhere;
}
.panel h2 { font-size: 16px; font-weight: 650; }
.entry { padding: 15px 0; border-bottom: 1px solid var(--ui-border); font-size: 14px; }
.entry:last-child { border: 0; padding-bottom: 0; }
.entry small { display: block; color: var(--ui-text-muted); font-size: 12px; margin-top: 5px; }
.line { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; justify-content: space-between; }
</style>
