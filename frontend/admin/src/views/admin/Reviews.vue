<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, ExternalLink, Gift, MessageSquareReply, RefreshCw, Search, Settings2, Star, Undo2 } from 'lucide-vue-next'
import { reviewAPI, type Review, type ReviewStats, type ReviewStatus } from '@/api/reviews'
import ListPagination from '@/components/ListPagination.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useAdminAuthStore } from '@/stores/auth'
import { adminUrl } from '@/utils/adminBase'
import { formatDate } from '@/utils/format'
import { notifySuccess } from '@/utils/notify'

const { t } = useI18n()
const auth = useAdminAuthStore()
const canModerate = computed(() => auth.hasPermission('POST:/admin/reviews/:id/moderate'))
const canReply = computed(() => auth.hasPermission('POST:/admin/reviews/:id/reply'))
const canOpenOrder = computed(() => auth.hasPermission('GET:/admin/orders') && auth.hasPermission('GET:/admin/orders/:id'))
const queues = ['pending', 'published', 'returned', 'rating', 'all', 'low'] as const
type Queue = ReviewStatus | 'all' | 'low'
const queue = ref<Queue>('pending')
const orderNo = ref('')
const productID = ref('')
const applied = ref<{ order_no?: string; product_id?: number }>({})
const reviews = ref<Review[]>([])
const stats = ref<ReviewStats>()
const page = ref(1)
const size = 20
const total = ref(0)
const pages = computed(() => Math.max(1, Math.ceil(total.value / size)))
const busy = ref(false)
const failed = ref(false)
const saving = ref(false)
const editor = ref<{ id: number; action: 'return' | 'reply'; text: string }>()
const length = computed(() => Array.from(editor.value?.text.trim() ?? '').length)
const productInvalid = computed(() => !!productID.value.trim() &&
  (!/^[1-9]\d*$/.test(productID.value.trim()) || !Number.isSafeInteger(Number(productID.value))))

let request = 0
async function load(target = page.value): Promise<void> {
  const serial = ++request
  busy.value = true
  failed.value = false
  editor.value = undefined
  if (auth.hasPermission('GET:/admin/review-stats')) {
    reviewAPI.stats().then(counts => {
      if (serial === request) stats.value = counts
    }).catch(() => {
      if (serial === request) stats.value = undefined
    })
  }
  try {
    const current = queue.value
    const result = await reviewAPI.list({
      ...applied.value, page: target, page_size: size,
      status: current === 'all' || current === 'low' ? undefined : current,
      low: current === 'low' || undefined,
    })
    if (serial !== request) return
    total.value = result.pagination?.total ?? result.data?.length ?? 0
    if (target > pages.value) return load(pages.value)
    page.value = target
    reviews.value = result.data || []
  } catch {
    if (serial !== request) return
    failed.value = true
    reviews.value = []
    total.value = 0
  } finally {
    if (serial === request) busy.value = false
  }
}

function search(reset = false) {
  if (reset) {
    productID.value = ''
    orderNo.value = ''
  }
  if (productInvalid.value || saving.value) return
  applied.value = {
    order_no: orderNo.value.trim() || undefined,
    product_id: Number(productID.value) || undefined,
  }
  load(1)
}

function switchQueue(next: Queue) {
  queue.value = next
  load(1)
}

async function submit(row: Review, action: 'approve' | 'return' | 'reply') {
  if (saving.value || busy.value || (action === 'reply' ? !canReply.value : !canModerate.value)) return
  const value = action === 'approve' ? '' : editor.value?.text.trim() || ''
  if (action !== 'approve' && (editor.value?.id !== row.id || editor.value.action !== action || length.value > 200)) return
  if ((action === 'return' && !value) || (action === 'reply' && value === (row.reply || ''))) return
  saving.value = true
  try {
    if (action === 'reply') await reviewAPI.reply(row.id, value, row.version)
    else await reviewAPI.moderate(row.id, action, value, row.version)
    notifySuccess(t('admin.common.operationSuccess'))
    await load()
  } catch {
    // The API client displays the error. Keep drafts until the operator refreshes.
  } finally {
    saving.value = false
  }
}

useAdminQuery({ page: queryValue(page, 'page'), queue: queryValue(queue, queues) }, () => load())

onMounted(() => load())
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold tracking-tight">{{ t('reviews.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('reviews.intro') }}</p>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button v-if="auth.hasPermission('GET:/admin/settings/reviews')" variant="outline" as-child>
          <router-link to="/settings/reviews"><Settings2 />{{ t('reviews.settings') }}</router-link>
        </Button>
        <Button variant="outline" :disabled="busy || saving" @click="load()">
          <RefreshCw :class="{ 'animate-spin': busy }" />{{ t('admin.common.refresh') }}
        </Button>
      </div>
    </header>
    <section class="space-y-3 rounded-xl border bg-card p-4 shadow-sm">
      <div class="flex flex-wrap gap-1.5">
        <Button v-for="key in queues" :key="key" :data-queue="key" :aria-pressed="queue === key"
          :variant="queue === key ? 'default' : 'secondary'" :disabled="saving" size="sm" class="rounded-full px-3"
          @click="switchQueue(key)">
          {{ t('reviews.queue.' + key) }}
          <span v-if="stats && (key === 'pending' || key === 'low')" class="rounded-full px-1.5 tabular-nums"
            :class="key === 'low' && stats.low > 0 ? 'bg-amber-100 text-amber-900 dark:bg-amber-950 dark:text-amber-200' : 'bg-background/20'">
            {{ stats[key] }}
          </span>
        </Button>
      </div>
      <form class="flex flex-wrap items-center gap-2" @submit.prevent="search()">
        <Input v-model="orderNo" name="order_no" type="search" maxlength="128" class="sm:max-w-72"
          :placeholder="t('reviews.orderNo')" :aria-label="t('reviews.orderNo')" />
        <Input v-model="productID" name="product_id" inputmode="numeric" class="sm:max-w-40"
          :placeholder="t('reviews.productID')" :aria-label="t('reviews.productID')" :aria-invalid="productInvalid" />
        <Button type="submit" :disabled="saving || productInvalid"><Search />{{ t('admin.common.search') }}</Button>
        <Button type="button" variant="ghost" :disabled="saving" @click="search(true)">{{ t('admin.common.reset') }}</Button>
        <span v-if="!busy && !failed" class="text-xs text-muted-foreground sm:ml-auto">{{ t('reviews.matches', { total }) }}</span>
      </form>
      <p v-if="productInvalid" class="text-xs text-destructive" role="alert">{{ t('reviews.invalidID') }}</p>
      <p v-if="stats && queue === 'low'" class="text-xs text-muted-foreground">{{ t('reviews.lowHint', { n: stats.low_rating }) }}</p>
    </section>
    <section class="divide-y rounded-xl border bg-card shadow-sm" :aria-busy="busy">
      <div v-if="busy || failed || !reviews.length" role="status" class="p-10 text-center text-sm text-muted-foreground">
        {{ t(busy ? 'admin.common.loading' : failed ? 'reviews.loadFailed' : 'reviews.empty') }}
      </div>
      <article v-for="row in reviews" v-else :key="row.id" class="space-y-3 p-4 sm:p-5">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5">
          <span class="break-all text-sm font-semibold">{{ t('reviews.buyer', { alias: row.alias }) }}</span>
          <span class="inline-flex gap-0.5" role="img" :aria-label="t('reviews.stars', { n: row.rating })">
            <Star v-for="n in 5" :key="n" class="size-4 fill-current" aria-hidden="true"
              :class="n <= row.rating ? 'text-amber-500' : 'text-muted-foreground/25'" />
          </span>
          <span class="rounded-full bg-muted px-2 py-0.5 text-xs">{{ t('reviews.queue.' + row.status) }}</span>
          <span v-if="stats && row.rating <= stats.low_rating" class="text-xs font-medium text-amber-700 dark:text-amber-400">
            {{ t('reviews.queue.low') }}
          </span>
          <time class="text-xs text-muted-foreground sm:ml-auto">{{ formatDate(row.updated_at) }}</time>
        </div>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 break-all text-xs text-muted-foreground">
          <span>#{{ row.product_id }} {{ row.product_title }} {{ row.sku_label }}</span>
          <a v-if="canOpenOrder" class="text-primary hover:underline" target="_blank" rel="noopener"
            :href="adminUrl('/orders?order_id=' + row.order_id)">
            {{ row.order_no }} <ExternalLink class="inline size-3" />
          </a>
          <span v-else>{{ row.order_no }}</span>
          <span v-if="row.reward_granted" class="inline-flex items-center gap-1 text-emerald-700 dark:text-emerald-400">
            <Gift class="size-3.5" />{{ t('reviews.rewardGranted') }}
          </span>
        </div>
        <p v-if="row.content" class="whitespace-pre-wrap text-sm leading-6 [overflow-wrap:anywhere]">{{ row.content }}</p>
        <div v-if="row.tags?.length" class="flex flex-wrap gap-1.5">
          <span v-for="tag in row.tags" :key="tag" class="rounded-md bg-muted px-2 py-1 text-xs">{{ t('reviews.tags.' + tag) }}</span>
        </div>
        <div v-if="row.reason || row.reply" class="rounded-lg bg-muted/60 p-3 text-sm">
          <p class="mb-1 text-xs text-muted-foreground">{{ t(row.reason ? 'reviews.reason' : 'reviews.merchant') }}</p>
          <p class="whitespace-pre-wrap [overflow-wrap:anywhere]">{{ row.reason || row.reply }}</p>
        </div>
        <form v-if="editor?.id === row.id" class="space-y-2" @submit.prevent="submit(row, editor.action)">
          <label :for="'review-' + row.id" class="text-sm font-medium">
            {{ t(editor.action === 'reply' ? 'reviews.replyLabel' : 'reviews.returnLabel') }}
          </label>
          <Textarea :id="'review-' + row.id" v-model="editor.text" :disabled="saving" rows="3" :required="editor.action === 'return'" />
          <div class="flex flex-wrap items-center justify-end gap-2">
            <span class="mr-auto text-xs text-muted-foreground" :class="{ 'text-destructive': length > 200 }">{{ length }} / 200</span>
            <Button type="button" size="sm" variant="outline" :disabled="saving" @click="editor = undefined">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" size="sm" :disabled="saving || length > 200 || (editor.action === 'return' ? !length : editor.text.trim() === (row.reply || ''))">
              {{ t(editor.action === 'return' ? 'reviews.confirmReturn' : length ? 'reviews.sendReply' : 'reviews.removeReply') }}
            </Button>
          </div>
        </form>
        <div v-else-if="row.status === 'pending' && canModerate || row.status === 'published' && (canModerate || canReply)" class="flex flex-wrap justify-end gap-2">
          <Button v-if="canModerate" :disabled="saving" size="sm" variant="outline" data-op="return"
            @click="editor = { id: row.id, action: 'return', text: '' }">
            <Undo2 />{{ t('reviews.return') }}
          </Button>
          <Button v-if="row.status === 'pending'" :disabled="saving" size="sm" data-op="approve" @click="submit(row, 'approve')">
            <Check />{{ t('reviews.approve') }}
          </Button>
          <Button v-else-if="canReply" :disabled="saving" size="sm" data-op="reply" @click="editor = { id: row.id, action: 'reply', text: row.reply || '' }">
            <MessageSquareReply />{{ t(row.reply ? 'reviews.editReply' : 'reviews.reply') }}
          </Button>
        </div>
      </article>
      <ListPagination v-if="!busy && !failed" :page="page" :total-page="pages" :total="total" @change-page="load" />
    </section>
  </div>
</template>
