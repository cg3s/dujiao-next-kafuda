<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, CreditCard, RefreshCw, ShieldCheck } from 'lucide-vue-next'
import { userApi } from '../api/client'
import CardActions from './personal/CardActions.vue'
import { useAppStore } from '../stores/app'
import { toast } from '../composables/useToast'
import { queryChoice, usePageState } from '../composables/usePageQuery'
import { isMemberView } from '../utils/memberView'
import { canIssue, issueTotal, type CardState } from '../utils/vcard'

const { t } = useI18n()
const app = useAppStore()
const tr = (key: string) => t('vcard.' + key)
const state = ref<CardState>()
const busy = ref(false)
const error = ref('')
const purpose = ref('ai')
const agreed = ref(false)
const confirm = ref('')
const selectedCode = ref('')

const dollars = ref('')
const offer = computed(() => state.value?.products?.find(item => item.code === selectedCode.value)
  ?? state.value?.products?.[0])
const selected = computed({
  get: () => offer.value?.code ?? '',
  set: (code: string) => { selectedCode.value = code },
})
const active = computed(() => state.value?.cards?.filter(c => !['closed', 'failed'].includes(c.status)) || [])
const cents = computed(() => /^\d{1,7}(\.\d{1,2})?$/.test(dollars.value) ? Math.round(Number(dollars.value) * 100) : 0)
const total = computed(() => {
  const s = state.value
  const p = offer.value
  if (!s || !p || cents.value < p.min || cents.value > p.max) return null
  return issueTotal(cents.value, s.rate, s.open_fee)
})

const money = (n: number, symbol = '¥') => symbol + (n / 100).toFixed(2)
function changeOffer() {
  dollars.value = ((offer.value?.min || 0) / 100).toFixed(2)
  confirm.value = ''
}
// Resolve only catalog codes offered to this account, never card or transaction data.
usePageState({
  offer: queryChoice(selectedCode, () => state.value?.products?.map(item => item.code) ?? []),
}, {
  enabled: () => !!state.value && canIssue(state.value),
  onRestore: changeOffer,
})
async function refresh() {
  if (busy.value || app.isResellerTenant) return
  busy.value = true
  confirm.value = ''
  error.value = ''
  try {
    state.value = (await userApi.get('/vcards')).data.data
    if (!state.value?.products?.some(item => item.code === selectedCode.value)) selectedCode.value = ''
    changeOffer()
  } catch (e) {
    state.value = undefined
    error.value = e instanceof Error ? e.message : tr('failed')
  } finally { busy.value = false }
}
async function run(action: string) {
  const s = state.value
  if (!s || busy.value || confirm.value !== action) return
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  busy.value = true
  const opening = action === 'open'
  const body = opening ? { version: s.version, account_version: s.account.version,
    code: offer.value?.code, amount: cents.value, expected: total.value } :
    { version: s.account.version, settings_version: s.version, ...(action === 'apply' && agreed.value ? { purpose: purpose.value, agreement: s.agreement } : {}) }
  let message = ''
  try {
    await userApi.post('/vcards/' + action, body)
    agreed.value = false

  } catch (e) { message = e instanceof Error ? e.message : tr('failed') }
  busy.value = false
  await refresh()
  if (message) error.value = message
}
onMounted(refresh)
</script>

<template>
  <main class="vc mx-auto max-w-4xl space-y-5 px-4 py-8 text-foreground">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <router-link to="/me" class="inline-flex items-center gap-2 text-sm"><ArrowLeft :size="16" />{{ tr('center') }}</router-link>
      <button class="secondary" :disabled="busy" @click="refresh"><RefreshCw :size="15" />{{ tr('refresh') }}</button>
    </div>
    <h1 class="text-2xl font-bold">{{ tr('title') }}</h1>
    <div v-if="state?.visible" class="rounded-2xl border border-emerald-500/25 bg-emerald-500/10 p-4 text-sm">
      <strong>{{ tr('demo') }} · {{ tr('demoWallet') }} {{ money(state.wallet) }}</strong>
      <p>{{ tr('demoHint') }}</p>
    </div>
    <p v-if="error" role="alert" class="rounded-2xl bg-red-500/10 p-4 text-sm text-red-600 dark:text-red-300">{{ error }}</p>
    <p v-if="!state && busy">{{ t('common.loading') }}</p>
    <section v-else-if="!state?.visible || app.isResellerTenant">{{ tr('unavailable') }}</section>
    <template v-else>
      <p v-if="!state.enabled || state.paused" class="rounded-2xl bg-amber-500/10 p-4 text-sm">{{ tr(!state.enabled ? 'off' : 'paused') }}</p>
      <section class="grid items-center gap-6 md:grid-cols-2">
        <div class="plastic">
          <div class="flex justify-between"><CreditCard :size="24" /><span>USD</span></div>
          <div class="text-lg tracking-widest">•••• •••• •••• {{ active[0]?.last4 || '••••' }}</div>
          <span>{{ tr('title') }}</span>
        </div>
        <div class="space-y-3">
          <div class="flex items-center gap-2 font-semibold"><ShieldCheck :size="18" />{{ tr(state.account.status || 'start') }}</div>
          <div v-if="state.account.reason" class="text-sm">{{ tr('reason_' + state.account.reason) }}</div>
          <dl>
            <div><dt>{{ tr(state.account.deposit ? 'held' : 'deposit') }}</dt><dd>{{ money(state.account.deposit || state.deposit) }}</dd></div>
            <div><dt>{{ tr('fee') }}</dt><dd>{{ money(state.open_fee) }}</dd></div>
            <div><dt>{{ tr('quota') }}</dt><dd>{{ active.length }} / {{ state.account.quota || 1 }}</dd></div>
          </dl>
          <p v-if="state.account.release_after > Date.now()/1000">{{ tr('releaseAfter') }} {{ new Date(state.account.release_after*1000).toLocaleString() }}</p>
        </div>
      </section>
      <section v-if="!confirm && state.enabled && !state.paused && !state.account.deposit" class="space-y-4">
        <h2>{{ tr('apply') }}</h2>
        <label>{{ tr('purpose') }}
          <select v-model="purpose"><option v-for="k in ['ai','developer','cloud']" :key="k" :value="k">{{ tr(k) }}</option></select>
        </label>
        <p>{{ tr('policy') }}</p>
        <label class="flex items-start gap-2"><input v-model="agreed" class="mt-1" type="checkbox" />{{ tr('accept') }} ({{ state.agreement }})</label>
        <button :disabled="!agreed || busy" @click="confirm = 'apply'">{{ tr('apply') }} · {{ money(state.deposit) }}</button>
      </section>
      <div v-if="!confirm && state.account.status === 'pending'">
        <button class="secondary" @click="confirm = 'withdraw'">{{ tr('withdraw') }}</button>
      </div>
      <CardActions v-for="c in active" :key="c.id + ':' + c.version" :card="c" :state="state" :disabled="busy || !!confirm" @reload="refresh" />
      <section v-if="!confirm && canIssue(state)" class="space-y-4">
        <h2>{{ tr('open') }}</h2>
        <label>{{ tr('product') }}
          <select v-model="selected" @change="changeOffer">
            <option v-for="p in state.products" :key="p.code" :value="p.code">{{ p.network }} · {{ tr('min') }} {{ money(p.min,'$') }}</option>
          </select>
        </label>
        <p v-if="offer?.restricted?.length">{{ tr('restricted') }} {{ offer.restricted.join(' / ') }}</p>
        <p>{{ tr('sampleHolder') }} · Demo Member</p>
        <label>{{ tr('amount') }} (USD)<input v-model="dollars" inputmode="decimal" /></label>
        <p v-if="offer">{{ money(offer.min,'$') }} – {{ money(offer.max,'$') }} · {{ tr('rate') }} {{ (state.rate / 10000).toFixed(4) }}</p>
        <dl v-if="total"><div><dt>{{ tr('rounded') }}</dt><dd>{{ money(total-state.open_fee) }}</dd></div>
          <div><dt>{{ tr('fee') }}</dt><dd>{{ money(state.open_fee) }}</dd></div>
          <div><dt>{{ tr('total') }}</dt><dd>{{ money(total) }}</dd></div></dl>
        <button :disabled="busy || !total" @click="confirm='open'">{{ tr('open') }}</button>
      </section>
      <button v-if="!confirm && !active.length && state.account.status === 'approved' && state.account.release_after <= Date.now()/1000" class="secondary" @click="confirm='exit'">{{ tr('exit') }}</button>
      <section v-if="confirm" class="space-y-4" aria-live="polite">
        <h2>{{ tr(confirm.split('/').pop() || 'confirm') }}</h2>
        <p v-if="confirm === 'open'">Demo Member · {{ money(cents,'$') }} · {{ tr('total') }} {{ money(total || 0) }}<br />{{ tr('issueInfo') }}</p>
        <p v-else-if="confirm === 'apply'">{{ tr('deposit') }} {{ money(state.deposit) }} · {{ tr(purpose) }}</p>
        <p v-else-if="confirm.endsWith('/freeze')">{{ tr('freezeInfo') }}</p>
        <div class="flex gap-3"><button class="secondary" :disabled="busy" @click="confirm=''">{{ tr('cancel') }}</button>
          <button :disabled="busy" @click="run(confirm)">{{ tr('confirm') }}</button></div>
      </section>
      <section v-if="state.operations?.length">
        <h2>{{ tr('operations') }}</h2>
        <dl><div v-for="op in state.operations" :key="op.ref">
          <dt>{{ tr(op.kind) }} · {{ tr(op.status) }}<p>{{ op.ref }}</p></dt>
          <dd>{{ money(op.amount,'$') }}<p v-if="op.fen">{{ money(op.fen) }}</p></dd>
        </div></dl>
      </section>
      <section v-if="state.events?.length">
        <h2>{{ tr('history') }}</h2>
        <dl><div v-for="event in state.events" :key="event.id">
          <dt>{{ tr(event.action) }}<p>{{ new Date(event.created_at).toLocaleString() }}</p></dt><dd>{{ event.amount ? money(event.amount) : '' }}</dd>
        </div></dl>
      </section>
    </template>
  </main>
</template>

<style scoped>
.vc section{border-radius:24px;padding:clamp(16px,3vw,28px);border:1px solid var(--ui-border);background:var(--ui-bg-elevated);overflow-wrap:anywhere}
.vc h2{font-weight:650;font-size:1.05rem}
.vc p,.vc label,.vc dl{font-size:.9rem;line-height:1.7}
.vc p,.vc dt{color:var(--ui-text-muted)}
.vc dl>div{display:flex;gap:12px;justify-content:space-between;padding:8px 0;border-bottom:1px solid var(--ui-border)}
.vc dd{font-weight:600;font-variant-numeric:tabular-nums}
.vc button{display:inline-flex;align-items:center;justify-content:center;gap:8px;padding:10px 18px;border-radius:30px;font-size:14px;background:var(--ui-text-primary);color:var(--ui-bg-page);font-weight:600;cursor:pointer}
.vc .secondary{background:var(--ui-bg-page);color:var(--ui-text-primary);border:1px solid var(--ui-border)}
.vc button:disabled{opacity:.45;cursor:not-allowed}
.vc label:not(.flex){display:block}
.vc input:not([type=checkbox]),.vc select{display:block;margin-top:6px;width:100%;background:var(--ui-bg-page);padding:11px 14px;border-radius:12px;border:1px solid var(--ui-border);font-size:16px}
.plastic{isolation:isolate;position:relative;overflow:hidden;aspect-ratio:1.68;padding:6%;color:white;border-radius:20px;display:flex;flex-direction:column;justify-content:space-between;background:radial-gradient(ellipse at top right,#10b981,transparent 70%),linear-gradient(125deg,#0b1c19,#0f5143);font-weight:600}
.plastic:before{content:'';position:absolute;inset:0;z-index:-1;transform:rotate(-28deg) scale(1.55);background:repeating-radial-gradient(ellipse at 85% 94%,transparent 0 6px,#6ee7b744 6.5px 7px);mask-image:linear-gradient(110deg,transparent 30%,black)}
</style>
