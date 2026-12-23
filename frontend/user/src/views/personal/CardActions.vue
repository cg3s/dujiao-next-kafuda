<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { userApi } from '../../api/client'
import { toast } from '../../composables/useToast'
import { isMemberView } from '../../utils/memberView'
import { transferQuote, type CardState, type VirtualCard } from '../../utils/vcard'

const props = defineProps<{state:CardState; card:VirtualCard; disabled:boolean}>()
const emit = defineEmits<{reload:[]}>()
const { t } = useI18n()
const tr = (k:string) => t('vcard.'+k)
const action = ref('')
const service = ref('Cursor')
const amount = ref('20.00')
const result = ref('success')
const busy = ref(false)
const error = ref('')
const now = ref(Math.floor(Date.now()/1000))
let ticker: ReturnType<typeof setInterval> | undefined
function clear() {
  if (ticker) clearInterval(ticker)
  ticker = undefined
}
watch(() => props.card.locked_until, end => {
  clear()
  if (!end) return
  ticker = setInterval(() => {
    now.value = Math.floor(Date.now()/1000)
    if (end <= now.value) { clear(); emit('reload') }
  },1000)
},{ immediate:true })
onUnmounted(clear)
const left = computed(() => Math.max(0,props.card.locked_until-now.value))
const cooldown = computed(() => props.card.last_spend + 72*3600)
const options = computed(() => {
  const {card:c,state:s} = props
  if (c.pending) return ['settle','reverse']
  if (c.blocked) return c.appeal ? [] : ['appeal']
  if (c.status==='opening') return []
  const items:string[] = []
  if (s.enabled && !s.paused) items.push('recharge')
  if (cooldown.value <= now.value && c.balance>100) items.push('refund')
  if (c.status==='active') items.push('freeze')
  else if (s.enabled && c.status==='frozen') items.push('unlock')
  if (c.service) items.push('unbind')
  if (s.enabled && c.status==='active') {
    if (c.service) items.push('spend','decline')
    else items.push('bind')
  }
  if (cooldown.value<=now.value && !c.service) items.push('close')
  return items
})
const needsAmount = computed(() => ['recharge','refund','spend'].includes(action.value))
const transfer = computed(() => ['recharge','refund','close'].includes(action.value))
const cents = computed(() => action.value==='close' ? props.card.balance : /^\d{1,5}(\.\d{1,2})?$/.test(amount.value) ? Math.round(Number(amount.value)*100) : 0)
const quote = computed(() => transfer.value ? transferQuote(action.value,cents.value,props.state,props.card) : null)
const invalid = computed(() => transfer.value ? quote.value===null || (action.value==='recharge' && (quote.value>props.state.wallet || props.state.topup_bps<150)) : action.value==='spend' && (cents.value<=0 || cents.value>props.card.balance))
const usd = (v:number) => '$'+(v/100).toFixed(2)
function choose(k:string) {
  error.value=''
  result.value='success'
  action.value=k
  amount.value = k==='refund' ? ((props.card.balance-100)/100).toFixed(2) : '20.00'
}
async function submit(){
  if (busy.value || props.disabled || invalid.value || !options.value.includes(action.value)) return
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  busy.value=true
  try{
    await userApi.post('/vcards/'+props.card.id+'/simulate',{
      action:action.value,amount:cents.value,expected:quote.value||0,result:result.value,service:service.value,
      version:props.card.version,settings_version:props.state.version,
    })
    choose('')
    emit('reload')
  }catch(e){error.value=e instanceof Error ? e.message : tr('failed')}
  finally{busy.value=false}
}
</script>
<template>
  <section class="space-y-4 rounded-3xl border bg-card p-5">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h2 class="font-semibold">•••• {{ card.last4 || '••••' }} · {{ tr(card.status) }}</h2>
        <p class="text-sm text-muted-foreground">{{ card.service || tr('unbound') }}</p>
      </div>
      <strong class="text-2xl tabular-nums">{{ usd(card.balance) }}</strong>
    </div>
    <p v-if="card.pending || card.status==='opening'" role="status">{{ tr('waiting') }}</p>
    <p v-if="card.appeal">{{ tr('appealing') }}</p>
    <p v-if="left">{{ tr('autoLock') }} {{ Math.floor(left/60) }}:{{ String(left%60).padStart(2,'0') }}</p>
    <p v-if="cooldown>now">{{ tr('cooldown') }} {{ new Date(cooldown*1000).toLocaleString() }}</p>
    <div v-if="!action" class="flex flex-wrap gap-2">
      <button v-for="k in options" :key="k" class="rounded-full border px-4 py-2 text-sm" :disabled="busy||disabled" @click="choose(k)">{{ tr(k) }}</button>
    </div>
    <form v-else class="space-y-3 border-t pt-4" @submit.prevent="submit">
      <h3 class="font-semibold">{{ tr(action) }} · {{ tr('demo') }}</h3>
      <label v-if="action==='bind'" class="block">{{ tr('service') }}
        <select v-model="service"><option v-for="s in ['ChatGPT','Cursor','Claude','Grok','OpenAI API','Midjourney','AWS']" :key="s">{{ s }}</option></select>
      </label>
      <label v-if="needsAmount" class="block">{{ tr('usd') }} (USD)<input v-model="amount" inputmode="decimal" /></label>
      <template v-if="transfer">
        <label class="block">{{ tr('scenario') }}
          <select v-model="result"><option v-for="k in ['success','pending','failure']" :key="k" :value="k">{{ tr(k) }}</option></select>
        </label>
        <p v-if="action==='recharge'">{{ tr('rate') }} {{ state.rate/10000 }} · {{ tr('charge') }} {{ state.topup_bps/100 }}% · {{ tr('minReload') }}</p>
        <p v-else>{{ tr('buyback') }} {{ Math.min(card.basis,state.rate,71800)/10000 }} · {{ tr('charge') }} {{ state.transfer_bps/100 }}% · {{ tr(action==='close'?'closing':'reserve') }}</p>
        <p v-if="quote!==null" class="font-semibold" aria-live="polite">{{ tr(action==='recharge'?'total':'credit') }} ¥{{ (quote/100).toFixed(2) }}</p>
      </template>
      <p v-if="action==='freeze'">{{ tr('freezeInfo') }}</p>
      <p v-if="invalid || error" role="alert" class="text-sm text-red-600 dark:text-red-300">{{ error || tr('amountError') }}</p>
      <div class="flex flex-wrap gap-3">
        <button type="button" class="rounded-full border px-4 py-2" :disabled="busy" @click="choose('')">{{ tr('cancel') }}</button>
        <button class="rounded-full bg-foreground px-5 py-2 text-background disabled:opacity-50" :disabled="disabled||busy||invalid">{{ tr('confirm') }}</button>
      </div>
    </form>
  </section>
</template>
<style scoped>
select,input{display:block;width:100%;background:var(--ui-bg-page);border:1px solid var(--ui-border);padding:10px;margin-top:6px;border-radius:12px}
p,label,button{font-size:14px}
button{cursor:pointer}
button:disabled{cursor:not-allowed;opacity:.5}
</style>
