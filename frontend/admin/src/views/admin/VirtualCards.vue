<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { CreditCard, RefreshCw, ShieldCheck } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAdminAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

type Settings = { version:number; enabled:boolean; public:boolean; members:string; paused:boolean; rate:number; topup_bps:number; transfer_bps:number; synced_at:number }
type Account = { user_id:number; version:number; status:string; purpose:string; applied_at:number; quota:number; deposit:number }
type Product = { product_code:string; network:string; issuing_area:string; open_fee_cents:number; recharge_fee_bps:number|null; min_amount_cents:number; max_amount_cents:number; min_recharge_cents:number }
type RecordRow = { created_at:string; status:string; kind:string; user_id:number; admin_id:number; action:string; amount:number; fen:number; ref:string; reference:string }
const { t } = useI18n()
const tr = (k:string) => t('vcard.'+k)
const auth = useAdminAuthStore()
const route = useRoute()
const tab = computed(() => String(route.meta.vcard))
const can = (s:string) => auth.hasPermission(s)
const busy = ref(false)
const settings = ref<Settings>()

const accounts = ref<Account[]>([])
const products = ref<Product[]>([])
const records = ref<RecordRow[]>([])
type CardInfo = {id:number; user_id:number; last4:string; balance:number; version:number; status:string; appeal:boolean; pending:string}
const cards=ref<CardInfo[]>([])
const picked=ref<CardInfo>()
const selected = ref<Account>()
const action = ref('')
const reason = ref('purpose')
const quota = ref(1)
const notice = ref('')
const status = ref('')
const page = ref(1)
const money = (n:number, symbol='¥') => symbol+(n/100).toFixed(2)
const path = '/admin/vcards/'
let pending = 0
const hasPilot = computed(() => settings.value?.public || !!settings.value?.members.trim())
const topup = ref('0')
const transfer = ref('0')
const feesValid = computed(() => [topup.value,transfer.value].every(n => /^\d{1,2}(\.\d{1,2})?$/.test(String(n))) && Number(topup.value)>=1.5)
async function load() {
  const seq = ++pending
  const selectedTab = tab.value
  busy.value = true
  action.value = ''
  selected.value = undefined
  picked.value = undefined
  try {
    const params = selectedTab === 'accounts' ? { status:status.value,page:page.value } : undefined
    const res = await api.get(path+selectedTab,{params})
    if (seq !== pending) return
    const data = res.data.data
    if (selectedTab === 'settings') {
      settings.value = data.settings

      topup.value = String(data.settings.topup_bps/100)
      transfer.value = String(data.settings.transfer_bps/100)
    } else if (selectedTab === 'products') products.value = data || []
    else if (selectedTab === 'cards') cards.value = data || []
    else if (selectedTab === 'accounts') accounts.value = data || []
    else records.value = data || []
  } catch {
    if (seq === pending) {
      settings.value = undefined
      accounts.value = []; cards.value = []; products.value = []; records.value = []
      notice.value = tr('loadError')
    }
  } finally { if (seq === pending) busy.value = false }
}
useAdminQuery({
  status: queryValue(status, ['pending', 'approved', 'exiting', 'released', 'withdrawn', 'rejected']),
  page: queryValue(page, 'page'),
}, load)

watch(tab, () => {
  notice.value = ''
  accounts.value = []; products.value = []; records.value = []
  void load()
},{immediate:true})
function review(k:string, a?:Account) {
  selected.value = a
  reason.value = 'purpose'
  quota.value = a?.quota || 1
  action.value = k
  notice.value = ''
}
async function submit() {
  if (busy.value || !action.value) return
  const key = action.value
  const a = selected.value
  const s = settings.value
  const seq = ++pending
  busy.value = true
  try {
    let summary = tr('saved')
    if (key === 'sync') {
      const m = (await api.post(path+'products/sync', {})).data.data
      summary = tr('available')+' '+money(m.available_cents,'$')+' · '+tr('debt')+' '+money(m.debt_cents,'$')
    } else if (key==='review' && picked.value) {
      await api.post(path+'cards/'+picked.value.id+'/review',{user_id:picked.value.user_id,version:picked.value.version})
    } else if (a) {
      await api.post(path+'accounts/'+a.user_id+'/'+key,{ version:a.version,quota:Number(quota.value),reason:reason.value })
    } else if (s) {
      const next = key==='disable' ? { ...s } : { ...s, topup_bps:Math.round(Number(topup.value)*100), transfer_bps:Math.round(Number(transfer.value)*100) }
      if (key === 'enable' || key === 'disable') next.enabled = key === 'enable'
      if (key === 'pause' || key === 'resume') next.paused = key === 'pause'
      await api.put(path+'settings',next)
    }
    if (seq === pending) notice.value = summary
  } catch {
    if (seq === pending) notice.value = tr('verify')
  } finally {
    if (seq === pending) await load()
  }
}
</script>

<template>
  <div class="vc-admin space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div><p class="text-sm text-muted-foreground">{{ tr('title') }}</p><h1 class="text-2xl font-semibold">{{ tr(tab) }}</h1></div>
      <Button variant="outline" :disabled="busy" @click="load"><RefreshCw class="size-4" /> {{ tr('refresh') }}</Button>
    </div>
    <p class="rounded-xl border border-blue-500/20 bg-blue-500/10 p-4 text-sm">{{ tr('demoHint') }}</p>
    <p v-if="notice" role="status" class="rounded-xl bg-muted p-4 text-sm">{{ notice }}</p>
    <section v-if="action" class="space-y-4" aria-live="polite">
      <h2>{{ tr(action) }} <span v-if="picked"> · #{{ picked.user_id }} / {{ picked.last4 }}</span><span v-if="selected"> · #{{ selected.user_id }}</span></h2>
      <p v-if="action==='disable'">{{ tr('disableInfo') }}</p>
      <p v-if="['enable','resume','configure'].includes(action)">{{ tr('scope') }} · {{ settings?.public ? tr('public') : settings?.members || tr('none') }}</p>
      <p v-if="action==='enable' && settings?.paused">{{ tr('pauseInfo') }}</p>
      <p v-if="action==='pause'">{{ tr('pauseInfo') }}</p>
      <p v-if="action==='sync'">{{ tr('syncInfo') }}</p>
      <label v-if="['approve','quota'].includes(action)">{{ tr('quota') }}<Input v-model.number="quota" type="number" min="1" max="10" /></label>
      <label v-if="action==='reject'">{{ tr('reason') }}<select v-model="reason"><option v-for="r in ['purpose','profile','risk']" :key="r" :value="r">{{ tr('reason_'+r) }}</option></select></label>
      <p v-if="action==='release'||action==='reject'">{{ tr('returnDeposit') }} {{ money(selected?.deposit || 0) }}</p>
      <div class="flex gap-3"><Button variant="outline" :disabled="busy" @click="action=''">{{ tr('cancel') }}</Button>
        <Button :variant="['disable','reject','release'].includes(action)?'destructive':'default'" :disabled="busy" @click="submit">{{ tr('confirm') }}</Button></div>
    </section>
    <template v-else-if="tab==='settings' && settings">
      <section class="space-y-5">
        <div class="pair">
          <div class="flex items-center gap-3"><CreditCard class="size-6" /><div><h2>{{ tr('master') }}</h2><p>{{ tr(settings.enabled?'on':'disabled') }}</p></div></div>
          <Switch :model-value="settings.enabled" :aria-label="tr('master')" :disabled="busy || !can('PUT:/admin/vcards/settings') || (!settings.enabled && (!hasPilot || !feesValid))" @update:model-value="review(settings.enabled?'disable':'enable')" />
        </div>
        <div class="pair border-t pt-4"><div><h2>{{ tr('sales') }}</h2><p>{{ tr('pauseInfo') }}</p></div>
          <Button variant="outline" :disabled="busy || !settings.enabled || !can('PUT:/admin/vcards/settings')" @click="review(settings.paused?'resume':'pause')">{{ tr(settings.paused?'resume':'pause') }}</Button></div>
        <div class="rounded-xl bg-muted p-4 text-sm leading-6">
          <div class="flex items-center gap-2 font-semibold"><ShieldCheck class="size-4" />{{ tr('demo') }}</div>
          <p>{{ tr('syncInfo') }}</p>

        </div>
      </section>
      <section class="space-y-4">
        <h2>{{ tr('scope') }}</h2>
        <label class="flex items-center gap-2"><input v-model="settings.public" type="checkbox" />{{ tr('public') }}</label>
        <label v-if="!settings.public">{{ tr('pilot') }}<Input v-model="settings.members" maxlength="4096" /></label>
        <p>{{ tr('pilotHelp') }}</p>
        <p v-if="!feesValid">{{ tr('minFee') }}</p>
        <div class="grid gap-4 md:grid-cols-2">
          <label>{{ tr('chargeRate') }} (%)<Input v-model="topup" type="text" inputmode="decimal" /></label>
          <label>{{ tr('outRate') }} (%)<Input v-model="transfer" type="text" inputmode="decimal" /></label>
        </div>
        <div class="pair">
          <p>{{ tr('rate') }} {{ settings.rate ? (settings.rate / 10000).toFixed(4) : '—' }} · {{ settings.synced_at ? new Date(settings.synced_at*1000).toLocaleString() : tr('never') }}</p>
          <Button :disabled="busy || !feesValid || !can('PUT:/admin/vcards/settings') || (settings.enabled && !hasPilot)" @click="review('configure')">{{ tr('configure') }}</Button>
        </div>
      </section>
    </template>
    <section v-else-if="tab==='products'" class="space-y-4">
      <div class="pair"><p>{{ tr('syncInfo') }}</p><Button v-if="can('POST:/admin/vcards/products/sync')" :disabled="busy" @click="review('sync')">{{ tr('sync') }}</Button></div>
      <div v-for="p in products" :key="p.product_code" class="border-t py-4">
        <h2>{{ p.product_code }} · {{ p.network }} · {{ p.issuing_area }}</h2>
        <div class="mt-3 grid grid-cols-2 gap-3 xl:grid-cols-4">
          <div><p>{{ tr('min') }}</p>{{ money(p.min_amount_cents,'$') }}</div>
          <div><p>{{ tr('rechargeMin') }}</p>{{ money(p.min_recharge_cents,'$') }}</div>
          <div><p>{{ tr('cost') }}</p>{{ money(p.open_fee_cents,'$') }}</div>
          <div><p>{{ tr('upstreamRate') }}</p>{{ p.recharge_fee_bps == null ? tr('unknown') : p.recharge_fee_bps/100+'%' }}</div>
        </div>
      </div>
      <p v-if="!products.length && !busy">{{ tr('empty') }}</p>
    </section>
    <section v-else-if="tab==='cards'">
      <div v-for="c in cards" :key="c.id" class="pair border-b py-4">
        <div><h2>#{{ c.user_id }} · •••• {{ c.last4 || '••••' }}</h2>
          <p>{{ tr(c.status) }} · {{ money(c.balance,'$') }} {{ c.pending ? tr('pending') : '' }}</p>
        </div>
        <Button v-if="c.appeal && can('POST:/admin/vcards/cards/:id/review')" :disabled="busy" @click="picked=c;review('review')">{{ tr('review') }}</Button>
      </div>
      <p v-if="!cards.length && !busy">{{ tr('empty') }}</p>
    </section>
    <section v-else-if="tab==='accounts'" class="space-y-3">
      <select v-model="status" :aria-label="tr('status')" @change="page=1;load()">
        <option value="">{{ tr('all') }}</option>
        <option v-for="k in ['pending','approved','exiting','released','withdrawn','rejected']" :key="k" :value="k">{{ tr(k) }}</option>
      </select>
      <div v-for="a in accounts" :key="a.user_id" class="pair border-t py-3">
        <div><h2>#{{ a.user_id }} · {{ tr(a.status) }}</h2>
          <p>{{ tr(a.purpose) }} · {{ new Date(a.applied_at*1000).toLocaleString() }}</p>
          <p>{{ tr('held') }} {{ money(a.deposit) }} · {{ tr('quota') }} {{ a.quota }}</p></div>
        <div class="flex flex-wrap gap-2">
          <template v-for="op in (a.status === 'pending' ? ['approve','reject'] : a.status === 'exiting' ? ['release'] : a.status === 'approved' ? ['quota'] : [])" :key="op">
            <Button v-if="can('POST:/admin/vcards/accounts/:id/'+op)" :variant="op==='reject'?'outline':'default'" :disabled="busy" @click="review(op,a)">{{ tr(op) }}</Button>
          </template>
        </div>
      </div>
      <p v-if="!accounts.length && !busy">{{ tr('empty') }}</p>
      <div class="pair"><Button variant="outline" :disabled="page<=1 || busy" @click="page--;load()">{{ tr('prev') }}</Button><span>{{ page }}</span><Button variant="outline" :disabled="accounts.length<50 || busy" @click="page++;load()">{{ tr('next') }}</Button></div>
    </section>
    <section v-else-if="['audit','operations'].includes(tab)">
      <div v-for="r in records" :key="r.ref||r.reference" class="pair border-b py-3">
        <div><h2>{{ tr(r.kind || r.action) }} · {{ r.user_id ? '#'+r.user_id : tr('operator')+' #'+r.admin_id }}</h2><p>{{ new Date(r.created_at).toLocaleString() }} · {{ r.ref || r.reference }}</p></div>
        <div>{{ r.status ? tr(r.status) : '' }} {{ r.fen ? money(r.fen) : r.amount ? money(r.amount,r.kind?'$':'¥') : '' }}</div>
      </div>
      <p v-if="!records.length && !busy">{{ tr('empty') }}</p>
    </section>
  </div>
</template>

<style scoped>
.vc-admin section { border:1px solid var(--border);border-radius:14px;background:var(--card);padding:20px;overflow-wrap:anywhere }
.vc-admin h2 {font-size:15px;font-weight:600}
.vc-admin p {color:var(--muted-foreground);font-size:13px;line-height:1.65}
.vc-admin label {font-size:14px}
.vc-admin label:not(.flex) {display:grid;gap:7px}
.vc-admin select {padding:7px 12px;border:1px solid var(--border);border-radius:8px;background:var(--background);max-width:100%}
.pair {display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap}
</style>
