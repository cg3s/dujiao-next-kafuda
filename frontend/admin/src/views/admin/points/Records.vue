<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Search } from 'lucide-vue-next'
import { points, type ActivityRecord, type RecordTab } from '@/api/points'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableHeader, TableHead, TableBody, TableCell, TableRow } from '@/components/ui/table'
import ListPagination from '@/components/ListPagination.vue'
import { formatDate, getLocalizedText } from '@/utils/format'

const props = defineProps<{ tab: RecordTab; campaignId?: number }>()
const { t, te } = useI18n()
const user = ref('')
const appliedUser = ref<number>()
const rows = ref<ActivityRecord[]>([])
const pageSize = 20
const page = ref(1)
const total = ref(0)
const loading = ref(false)
const failed = ref(false)
const fields = computed(() => ({
  batches: ['imported', 'duplicates', 'admin'],
  redemptions: ['user', 'deducted'],
  ledger: ['user', 'kind', 'amount', 'balance', 'admin'],
})[props.tab])

function kindName(kind: ActivityRecord['kind']) {
  return kind && te('points.kinds.' + kind) ? t('points.kinds.' + kind) : '—'
}

function reference(row: ActivityRecord) {
  if (row.campaign_id) return '#' + row.campaign_id + ' ' + getLocalizedText(row.name)
  const type = row.kind === 'adjustment' && row.source_kind ? kindName(row.source_kind) : ''
  const id = row.source_id ? '#' + row.source_id : ''
  return [type, id].filter(Boolean).join(' ') || '—'
}

async function load(next = 1, filter = appliedUser.value) {
  if (loading.value) return
  loading.value = true
  failed.value = false
  try {
    const data = await points.records(props.tab, { campaign_id: props.campaignId, user_id: filter, page: next, page_size: pageSize })
    rows.value = data.items ?? []
    total.value = data.total
    page.value = next
    appliedUser.value = filter
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
function search() {
  appliedUser.value = user.value ? Number(user.value) : undefined
  load(1)
}
function reset() {
  user.value = ''
  search()
}
useAdminQuery({ [props.tab + '_page']: queryValue(page, 'page') }, () => load(page.value))

onMounted(() => load(page.value))
</script>

<template>
  <section class="min-w-0 overflow-hidden rounded-2xl border bg-card shadow-sm">
    <header class="flex flex-wrap items-center justify-between gap-3 p-5">
      <h2 class="font-semibold">{{ t('points.' + tab) }}</h2>
      <form v-if="tab !== 'batches'" class="flex flex-wrap gap-2" @submit.prevent="search">
        <Input v-model="user" type="number" min="1" max="9007199254740991" step="1" class="sm:w-40"
          :aria-label="t('points.user')" :placeholder="t('points.user')" :disabled="loading" />
        <Button type="submit" variant="outline" :disabled="loading"><Search />{{ t('admin.common.search') }}</Button>
        <Button type="button" variant="ghost" :disabled="loading" @click="reset">{{ t('admin.common.reset') }}</Button>
      </form>
    </header>
    <div v-if="failed || loading || !rows.length" class="border-t p-8 text-center text-muted-foreground">
      {{ t(loading ? 'admin.common.loading' : failed ? 'points.loadFailed' : 'points.empty') }}
      <Button v-if="failed" variant="outline" class="ml-2" @click="load(page)">{{ t('admin.common.refresh') }}</Button>
    </div>
    <template v-else>
      <Table class="whitespace-nowrap border-t tabular-nums">
        <TableHeader>
          <TableRow>
            <TableHead class="pl-5">{{ t('points.record') }}</TableHead>
            <TableHead>{{ t(tab === 'ledger' ? 'points.earn.reference' : 'points.campaign') }}</TableHead>
            <TableHead v-for="field in fields" :key="field">{{ t('points.' + field) }}</TableHead>
            <TableHead>{{ t('points.time') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="row in rows" :key="row.id">
            <TableCell class="pl-5">#{{ row.id }}</TableCell>
            <TableCell class="max-w-xs whitespace-normal break-words">{{ reference(row) }}</TableCell>
            <template v-if="tab === 'batches'">
              <TableCell>{{ row.imported }}</TableCell>
              <TableCell>{{ row.duplicates }}</TableCell>
              <TableCell>{{ row.admin_id || '—' }}</TableCell>
            </template>
            <template v-else>
              <TableCell>{{ row.user_id }}</TableCell>
              <TableCell v-if="tab === 'redemptions'">{{ row.cost }}</TableCell>
              <template v-else>
                <TableCell>{{ kindName(row.kind) }}</TableCell>
                <TableCell :class="{ 'text-emerald-600 dark:text-emerald-400': Number(row.amount) > 0, 'text-destructive': Number(row.amount) < 0 }">
                  {{ Number(row.amount) > 0 ? '+' : '' }}{{ row.amount }}
                </TableCell>
                <TableCell>{{ row.balance }}</TableCell>
                <TableCell>{{ row.admin_id || '—' }}</TableCell>
              </template>
            </template>
            <TableCell>{{ formatDate(row.created_at) }}</TableCell>
          </TableRow>
        </TableBody>
      </Table>
      <ListPagination :page="page" :total="total" :total-page="Math.ceil(total / pageSize)" @change-page="load($event)" />
    </template>
  </section>
</template>
