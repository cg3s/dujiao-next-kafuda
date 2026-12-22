<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminProduct } from '@/api/types'
import { languages, optionalTierSizes, type Campaign, type Preview } from '@/api/groupBuys'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { getLocalizedText } from '@/utils/format'
import { formatCurrentLocaleSkuSpec } from '@/utils/sku'
import { useAdminAuthStore } from '@/stores/auth'
import { commitments, limitFields, memberOptions, modes, pilotMembers, rewardFields, shanghaiDate, validateAudience, withOffset } from './campaign'

const form = defineModel<Campaign>({ required: true })
const props = defineProps<{ editable: boolean, preview?: Preview }>()
const { t, locale } = useI18n()
const auth = useAdminAuthStore()
const lang = ref<typeof languages[number]>('zh-CN')
const pilots = ref(form.value.pilot_user_ids.join(', '))
const audienceError = computed(() => validateAudience(form.value))
function setPilots(raw: string | number) {
  pilots.value = String(raw)
  form.value.pilot_user_ids = pilotMembers(pilots.value)
}
const keyword = ref('')
const products = ref<AdminProduct[]>([])
const product = ref<AdminProduct>()
const loading = ref(false)
const editableSkus = computed(() => props.editable && auth.hasPermission('GET:/admin/products') && auth.hasPermission('GET:/admin/products/:id'))
const skus = computed(() => product.value?.skus?.filter(sku => sku.is_active) ?? [])
const timing = computed(() => {
  const f = form.value
  if (!f.starts_at || !f.ends_at || !f.invite_hours || !f.confirm_hours) return ''
  const last = shanghaiDate(withOffset(f.ends_at), f.invite_hours)
  const first = shanghaiDate(withOffset(f.starts_at), f.confirm_hours)
  return t('groupBuys.example', { last: last.replace('T', ' '), first: first.replace('T', ' ') })
})
const capacity = computed(() => {
  const { reserve, available } = commitments(form.value)
  if (!(reserve > 0) || !Number.isFinite(available)) return
  return {
    amount: props.preview?.reserve_per_group ?? (reserve / 100).toFixed(2),
    count: Math.max(0, props.preview?.max_groups ?? Math.floor(available / reserve)),
  }
})

async function search() {
  loading.value = true
  try {
    const response = await adminAPI.getProducts({ search: keyword.value.trim() || undefined, page: 1, page_size: 100 })
    products.value = (response.data.data ?? []).filter((row: AdminProduct) => row.is_active)
  } catch {
    products.value = []
  } finally {
    loading.value = false
  }
}
async function select(id: number) {
  if (!id) return
  loading.value = true
  try {
    const response = await adminAPI.getProduct(id)
    const value: AdminProduct = response.data.data
    if (form.value.product_id !== id) {
      form.value.product_id = id
      form.value.sku_ids = []
      form.value.mode = value.fulfillment_type === 'quefa_hosted' ? 'platform_collect' : 'merchant'
    }
    product.value = value
  } catch {
    // Preserve the previous selection if the product could not be loaded.
  } finally {
    loading.value = false
  }
}
const enabledTiers = computed(() => new Set(form.value.tiers.map(tier => tier.size)))
const tierHint = computed(() => {
  const sizes = enabledTiers.value
  if (sizes.has(4)) return sizes.has(3) ? '' : t('groupBuys.threeUsesTwo')
  if (sizes.has(5)) return t(sizes.has(3) ? 'groupBuys.fourUsesThree' : 'groupBuys.middleUsesTwo')
  return ''
})
function setTier(size: typeof optionalTierSizes[number], checked: boolean) {
  const f = form.value
  f.tiers = f.tiers.filter(tier => tier.size !== size)
  if (checked) {
    // Enabling a missing tier starts with the payout already effective at this size.
    const previous = f.tiers.filter(tier => tier.size < size).pop() ?? f
    f.tiers.push({ size, leader_reward: previous.leader_reward, member_reward: previous.member_reward })
    f.tiers.sort((a, b) => a.size - b.size)
  }
}
onMounted(async () => {
  if (!editableSkus.value) return
  await search()
  if (form.value.product_id) await select(form.value.product_id)
})
</script>

<template>
  <div class="grid gap-4 lg:grid-cols-2">
    <fieldset :disabled="!editable" class="grid min-w-0 gap-4 rounded-xl border bg-card p-4 sm:grid-cols-[1fr_2fr] lg:col-span-2">
      <div class="space-y-2">
        <h3 class="font-semibold">{{ t('groupBuys.audience') }}</h3>
        <label class="grid gap-1.5">{{ t('groupBuys.rollout') }}
          <Input type="number" min="0" max="100" step="1" name="rollout_percent" :model-value="form.rollout_percent"
            @update:model-value="value => form.rollout_percent = value === '' ? NaN : Number(value)" />
        </label>
        <p class="text-xs leading-5 text-muted-foreground">{{ t('groupBuys.rolloutHint') }}</p>
      </div>
      <div class="space-y-2">
        <label class="grid gap-1.5">{{ t('groupBuys.pilotMembers') }}
          <Textarea :model-value="pilots" name="pilot_user_ids" :placeholder="t('groupBuys.pilotHint')" rows="2"
            @update:model-value="setPilots" />
        </label>
        <p v-if="audienceError" class="text-destructive" role="alert">{{ t('groupBuys.' + audienceError) }}</p>
        <p v-else class="text-sm font-medium text-primary">
          {{ form.pilot_user_ids.length ? t('groupBuys.pilotOnly', { n: form.pilot_user_ids.length }) : t('groupBuys.ratio', { n: form.rollout_percent }) }}
        </p>
      </div>
      <div class="space-y-3 border-t pt-4 sm:col-span-2">
        <h3 class="font-semibold">{{ t('groupBuys.memberAudience') }}</h3>
        <p class="text-xs leading-5 text-muted-foreground">{{ t('groupBuys.memberAudienceHint') }}</p>
        <div class="grid gap-3 sm:grid-cols-2">
          <label v-for="key in memberOptions" :key="key" class="flex items-center justify-between gap-2 rounded-lg border px-3 py-2">
            {{ t('groupBuys.' + key) }}
            <Switch v-model="form[key]" :aria-label="t('groupBuys.' + key)" :disabled="!editable" />
          </label>
        </div>
      </div>
    </fieldset>
    <section class="min-w-0 space-y-4 rounded-xl border bg-card p-4">
      <h3 class="font-semibold">{{ t('groupBuys.basic') }}</h3>
      <div class="flex flex-wrap gap-1">
        <Button v-for="language in languages" :key="language" size="sm" :variant="lang === language ? 'secondary' : 'ghost'"
          @click="lang = language">{{ t('groupBuys.' + language) }}</Button>
      </div>
      <fieldset :key="lang" class="min-w-0 space-y-3" :disabled="!editable">
        <label class="grid gap-1.5">{{ t('groupBuys.name') }}<Input v-model="form.names[lang]" maxlength="100" /></label>
        <label class="grid gap-1.5">{{ t('groupBuys.terms') }}<Textarea v-model="form.terms[lang]" rows="4" /></label>
        <label class="grid gap-1.5">{{ t('groupBuys.poster') }}<Textarea v-model="form.poster[lang]" rows="2" /></label>
        <details class="text-muted-foreground">
          <summary class="cursor-pointer">{{ t('groupBuys.mobilePreview') }}</summary>
          <div class="mx-auto mt-2 max-w-xs space-y-2 whitespace-pre-wrap break-words rounded-2xl bg-muted p-4">
            <strong class="text-base text-foreground">{{ form.names[lang] }}</strong>
            <p>{{ form.poster[lang] }}</p>
            <p class="border-t pt-2">{{ form.terms[lang] }}</p>
          </div>
        </details>
      </fieldset>
    </section>
    <fieldset :disabled="!editable" class="min-w-0 space-y-4 rounded-xl border bg-card p-4">
      <h3 class="font-semibold">{{ t('groupBuys.schedule') }} · {{ form.timezone }}</h3>
      <label v-for="key in (['starts_at', 'ends_at'] as const)" :key="key" class="grid gap-1.5">{{ t('groupBuys.' + key) }}
        <Input v-model="form[key]" type="datetime-local" step="1" />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label v-for="key in limitFields" :key="key" class="grid gap-1.5">
          {{ t('groupBuys.' + key) }}
          <Input :model-value="form[key]" type="number" min="1" @update:model-value="value => form[key] = Number(value)" />
        </label>
      </div>
      <p v-if="timing" class="rounded-lg bg-muted p-3 text-xs leading-5 text-muted-foreground">{{ timing }}</p>
    </fieldset>
    <fieldset :disabled="!editable" class="min-w-0 space-y-4 rounded-xl border bg-card p-4">
      <h3 class="font-semibold">{{ t('groupBuys.scope') }}</h3>
      <template v-if="editableSkus">
        <div class="flex gap-2">
          <Input v-model="keyword" :placeholder="t('groupBuys.productSearch')" @keydown.enter.prevent="search" />
          <Button variant="outline" :disabled="loading" @click="search">{{ t('admin.common.search') }}</Button>
        </div>
        <select :value="form.product_id" :disabled="loading" class="h-9 w-full rounded-md border bg-background px-2"
          :aria-label="t('groupBuys.scope')" @change="select(Number(($event.target as HTMLSelectElement).value))">
          <option value="0" disabled>{{ t('groupBuys.chooseProduct') }}</option>
          <option v-if="form.product_id && !products.some(p => p.id === form.product_id)" :value="form.product_id">
            #{{ form.product_id }} {{ getLocalizedText(product?.title) }}
          </option>
          <option v-for="p in products" :key="p.id" :value="p.id">#{{ p.id }} {{ getLocalizedText(p.title) }}</option>
        </select>
        <div v-if="product" class="space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-muted-foreground">{{ t('groupBuys.selected', { n: form.sku_ids.length }) }}</span>
            <div class="flex gap-1">
              <Button size="xs" variant="ghost" @click="form.sku_ids = skus.map(sku => sku.id)">{{ t('groupBuys.selectAll') }}</Button>
              <Button size="xs" variant="ghost" @click="form.sku_ids = []">{{ t('admin.common.reset') }}</Button>
            </div>
          </div>
          <div class="max-h-52 divide-y overflow-auto rounded-lg border">
            <label v-for="sku in skus" :key="sku.id" class="flex items-center gap-2 px-3 py-2 hover:bg-muted">
              <input v-model="form.sku_ids" type="checkbox" :value="sku.id" />
              <span class="min-w-0 flex-1 break-words">#{{ sku.id }} {{ formatCurrentLocaleSkuSpec(sku.spec_values, locale) || sku.sku_code }}</span>
              <span class="tabular-nums">¥{{ sku.price_amount }}</span>
            </label>
            <p v-if="!skus.length" class="p-3 text-muted-foreground">{{ t('groupBuys.noSkus') }}</p>
          </div>
        </div>
      </template>
      <p v-if="form.product_id" class="break-words font-mono text-xs text-muted-foreground">
        {{ t('groupBuys.product') }} #{{ form.product_id }} · SKU {{ form.sku_ids.join(', ') }}
      </p>
      <label class="grid gap-1.5">{{ t('groupBuys.mode') }}
        <select v-model="form.mode" class="h-9 rounded-md border bg-background px-2">
          <option v-for="mode in modes" :key="mode" :value="mode">{{ t('groupBuys.' + mode) }}</option>
        </select>
      </label>
      <label v-for="flag in (['allow_discounts', 'allow_public'] as const)" :key="flag" class="flex items-center justify-between gap-2">
        {{ t('groupBuys.' + flag) }}<Switch v-model="form[flag]" :aria-label="t('groupBuys.' + flag)" :disabled="!editable" />
      </label>
    </fieldset>
    <fieldset :disabled="!editable" class="min-w-0 space-y-4 rounded-xl border bg-card p-4">
      <h3 class="font-semibold">{{ t('groupBuys.rewards') }}</h3>
      <div class="grid grid-cols-2 gap-3">
        <label v-for="key in rewardFields" :key="key" class="grid gap-1.5">
          {{ t('groupBuys.tier', { n: 2 }) }} · {{ t('groupBuys.' + key) }}
          <Input v-model="form[key]" :name="key" inputmode="decimal" />
        </label>
      </div>
      <div class="flex flex-wrap items-center gap-4">
        <label v-for="size in optionalTierSizes" :key="size" class="flex items-center gap-2">
          <Switch :model-value="enabledTiers.has(size)" :disabled="!editable"
            :aria-label="t('groupBuys.tier', { n: size })" @update:model-value="setTier(size, $event)" />
          {{ t('groupBuys.tier', { n: size }) }}
        </label>
        <span v-if="tierHint" class="text-xs text-muted-foreground">{{ tierHint }}</span>
      </div>
      <div v-for="tier in form.tiers" :key="tier.size" class="grid grid-cols-2 gap-3">
        <label v-for="key in rewardFields" :key="key" class="grid gap-1.5">
          {{ t('groupBuys.tier', { n: tier.size }) }} · {{ t('groupBuys.' + key) }}
          <Input v-model="tier[key]" :name="key + '_' + tier.size" inputmode="decimal" />
        </label>
      </div>
      <div class="grid grid-cols-2 gap-3 border-t pt-3">
        <label v-for="key in (['profit_floor', 'budget'] as const)" :key="key" class="grid gap-1.5">
          {{ t('groupBuys.' + key) }}<Input v-model="form[key]" :name="key" inputmode="decimal" />
        </label>
      </div>
      <p v-if="capacity" class="rounded-lg bg-muted p-3 tabular-nums" :class="{ 'text-destructive': !capacity.count }">
        {{ t('groupBuys.capacity', capacity) }}
      </p>
    </fieldset>
  </div>
</template>
