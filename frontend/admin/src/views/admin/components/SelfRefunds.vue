<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAdminAuthStore } from '@/stores/auth'
import { adminAPI } from '@/api/admin'
import { adminUrl } from '@/utils/adminBase'
import { formatDate } from '@/utils/format'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
const feedback = ref('')

type Row = {
  number: string; order_id: number; order_no: string; status: string; method: string; amount: string; currency: string
  wallet: string; online: string; created_at: string; reason: string; note: string; provider: string; trade: string
  upstream_ref: string; upstream_done: boolean; external_ref: string; admin_id: number; review_note: string; collection: string
}
const flags = ['enabled', 'guest', 'member', 'wallet', 'original'] as const
const limits = ['hours', 'limit', 'daily'] as const
type Policy = Record<typeof flags[number], boolean> & Record<typeof limits[number], number> & {
  products: Record<string, string>; channels: number[]
}
const { t } = useI18n()
const auth = useAdminAuthStore()
const canWrite = auth.hasPermission('POST:/admin/self-refunds/:id')
const emit = defineEmits<{ settled: [] }>()
const states = ['review', 'manual', 'exception', 'ready', 'upstream', 'checking', 'refunded', 'rejected']
const rows = ref<Row[]>([])
const status = ref('')
const page = ref(1)
const pages = ref(1)
const policy = ref<Policy>()
const channels = ref('')
const product = ref('')
const action = ref('')
const selected = ref('')
const receipt = ref('')
const note = ref('')
const busy = ref(false)
const loading = ref(false)
const load = async (current = 1) => {
  loading.value = true
  try {
    const { data } = await adminAPI.selfRefunds({ page: current, status: status.value })
    rows.value = data.data || []
    page.value = current
    pages.value = data.pagination?.total_page || 1
    selected.value = ''
  } finally { loading.value = false }
}
useAdminQuery({ refund_page: queryValue(page, 'page'), refund_status: queryValue(status, states) }, () => load(page.value))

onMounted(async () => {
  await load(page.value)
  if (auth.hasPermission('GET:/admin/settings/self-refunds')) {
    const { data } = await adminAPI.selfRefundPolicy()
    const p: Policy = data.data
    p.products ||= {}
    channels.value = (p.channels || []).join(', ')
    policy.value = p
  }
})
function addProduct() {
  if (!policy.value || !/^[1-9]\d{0,9}$/.test(product.value)) return
  policy.value.products[product.value] ||= 'review'
  product.value = ''
}
async function save() {
  if (!policy.value || busy.value) return
  const ids = channels.value.split(/[,，\s]+/).filter(Boolean)
  if (ids.some(id => !/^[1-9]\d{0,9}$/.test(id))) { feedback.value = t('selfRefund.invalid'); return }
  busy.value = true
  try {
    await adminAPI.saveSelfRefundPolicy({ ...policy.value, channels: [...new Set(ids.map(Number))] })
    feedback.value = t('selfRefund.saved')
  } finally { busy.value = false }
}
function select(row: Row, key: string) {
  selected.value = row.number
  action.value = key
  note.value = receipt.value = ''
}
async function decide(row: Row) {
  if (busy.value || selected.value !== row.number) return
  busy.value = true
  try {
    await adminAPI.decideSelfRefund(row.order_id, { number: row.number, action: action.value, note: note.value, receipt: receipt.value })
    emit('settled')
    await load(page.value)
  } finally { busy.value = false }
}
</script>

<template>
  <section class="rounded-xl border bg-card p-4">
    <div class="flex flex-wrap items-center gap-3">
      <h2 class="mr-auto text-lg font-semibold">{{ t('selfRefund.title') }}</h2>
      <select v-model="status" class="rounded-md border bg-card px-3 py-2 text-sm" :disabled="loading || busy" @change="load()">
        <option value="">{{ t('selfRefund.all') }}</option>
        <option v-for="key in states" :key="key" :value="key">{{ t('selfRefund.' + key) }}</option>
      </select>
      <Button variant="outline" :disabled="loading || busy" @click="load(page)">{{ t('selfRefund.refresh') }}</Button>
    </div>
    <details v-if="policy && auth.hasPermission('PUT:/admin/settings/self-refunds')" class="mt-4 rounded-lg bg-muted/50 p-3 text-sm">
      <summary class="cursor-pointer font-medium">{{ t('selfRefund.policy') }} · {{ t(policy.enabled ? 'selfRefund.on' : 'selfRefund.off') }}</summary>
      <form class="mt-4 space-y-4" @submit.prevent="save">
        <div class="flex flex-wrap gap-5">
          <label v-for="key in flags" :key="key" class="flex items-center gap-2"><input v-model="policy[key]" type="checkbox" />{{ t('selfRefund.' + key) }}</label>
        </div>
        <p class="text-muted-foreground">{{ t('selfRefund.hint') }}</p>
        <div class="grid gap-3 md:grid-cols-3">
          <label v-for="key in limits" :key="key">{{ t('selfRefund.' + key) }}
            <Input v-model.number="policy[key]" type="number" min="1" required />
          </label>
        </div>
        <label class="block">{{ t('selfRefund.channels') }}<Input v-model="channels" /></label>
        <p class="text-muted-foreground">{{ t('selfRefund.routing') }}</p>
        <div class="flex flex-wrap items-center gap-2">
          <Input v-model="product" :placeholder="t('selfRefund.product')" class="w-44" />
          <Button type="button" variant="outline" @click="addProduct">{{ t('selfRefund.add') }}</Button>
        </div>
        <div v-for="(_, id) in policy.products" :key="id" class="flex items-center gap-4">
          <span>{{ t('selfRefund.product') }} {{ id }}</span>
          <select v-model="policy.products[id]" class="rounded-md border bg-card p-2">
            <option v-for="mode in ['off', 'review', 'allow']" :key="mode" :value="mode">{{ t('selfRefund.' + mode) }}</option>
          </select>
          <Button type="button" variant="outline" @click="delete policy.products[id]">{{ t('selfRefund.remove') }}</Button>
        </div>
        <Button type="submit" :disabled="busy">{{ t('selfRefund.save') }}</Button>
        <p role="status">{{ feedback }}</p>
      </form>
    </details>
    <div v-if="!rows.length && !loading" class="py-5 text-center text-sm text-muted-foreground">{{ t('selfRefund.empty') }}</div>
    <article v-for="row in rows" :key="row.number" class="mt-4 space-y-2 break-all border-t pt-4 text-sm">
      <div class="flex flex-wrap items-center gap-3">
        <a :href="adminUrl('/orders?order_id=' + row.order_id)" class="font-mono text-primary underline">{{ row.order_no }}</a>
        <span class="rounded-md bg-muted px-2 py-1 font-medium">{{ t('selfRefund.' + row.status) }}</span>
        <span class="text-muted-foreground">{{ formatDate(row.created_at) }}</span>
        <b class="ml-auto">{{ row.amount }} {{ row.currency }} · {{ t('selfRefund.' + row.method) }}</b>
      </div>
      <p>{{ t('selfRefund.' + row.reason) }} {{ row.note }}</p>
      <p v-if="row.method === 'original'">{{ t('selfRefund.original') }} {{ row.online }} · {{ t('selfRefund.wallet') }} {{ row.wallet }}</p>
      <p class="text-muted-foreground">{{ row.number }} · {{ row.provider }} {{ row.trade }} · {{ row.collection }} {{ row.upstream_ref }} {{ row.external_ref }}</p>
      <p v-if="row.admin_id">#{{ row.admin_id }} {{ row.review_note }}</p>
      <div v-if="canWrite && !busy" class="flex flex-wrap gap-2">
        <Button v-for="key in row.status === 'review' ? ['approve','reject'] : row.status === 'manual' ? ['confirm'] : row.status === 'exception' ? ['recheck'] : []"
          :key="key" size="sm" variant="outline" @click="select(row,key)">{{ t('selfRefund.' + key) }}</Button>
      </div>
      <form v-if="selected === row.number" class="space-y-3 rounded-lg border p-4" @submit.prevent="decide(row)">
        <p class="font-semibold">{{ t('selfRefund.' + action + 'Hint') }}</p>
        <Input v-if="action === 'confirm'" v-model="receipt" maxlength="128" :placeholder="t('selfRefund.receipt')" required />
        <Input v-model="note" maxlength="300" :placeholder="t('selfRefund.note')" :required="action === 'reject'" />
        <div class="flex gap-2">
          <Button type="submit" :disabled="busy">{{ t('selfRefund.' + action) }}</Button>
          <Button type="button" variant="outline" :disabled="busy" @click="selected = ''">{{ t('selfRefund.cancel') }}</Button>
        </div>
      </form>
    </article>
    <div v-if="pages > 1" class="mt-3 flex items-center justify-end gap-3">
      <Button variant="outline" :disabled="page <= 1 || loading || busy" @click="load(page - 1)">‹</Button>
      {{ page }} / {{ pages }}
      <Button variant="outline" :disabled="page >= pages || loading || busy" @click="load(page + 1)">›</Button>
    </div>
  </section>
</template>
