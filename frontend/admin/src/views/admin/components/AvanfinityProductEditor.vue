<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { simulator, type ProductInput, type SimProduct, type SimState } from '@/api/avanfinity'

const props = defineProps<{ state: SimState; product?: SimProduct }>()
const emit = defineEmits<{ close: []; saved: [id: number] }>()
const { t } = useI18n()
const title = ref(props.product?.title ?? '')
const percent = ref(props.product?.pricing.percent ?? '10')
const cap = ref(props.product?.pricing.max_markup ?? '150')
const busy = ref(false)
const failed = ref(false)
const result = ref(props.product)
const rows = reactive(props.state.options.map(quote => {
  const code = ['AV', quote.plan, quote.country, quote.currency].join('-')
  const sku = props.product?.skus.find(s => s.code === code)
  return { code, quote, selected: !!sku, active: sku?.active ?? false, markup: sku?.direct_markup_percent ?? '' }
}))
const removed = props.product?.skus.filter(s => !s.available) ?? []
const payload = computed<ProductInput>(() => ({
  id: props.product?.id ?? 0,
  version: props.product?.version ?? 0,
  config_version: props.state.config.version,
  title: title.value.trim(),
  pricing: { percent: String(percent.value).trim(), max_markup: String(cap.value).trim() },
  skus: [
    ...rows.filter(r => r.selected).map(r => ({
      code: r.code, active: r.active, direct_markup_percent: String(r.markup).trim() || null,
    })),
    ...removed.map(s => ({ code: s.code, active: false, direct_markup_percent: s.direct_markup_percent })),
  ],
}))
const prices = computed(() => new Map(result.value?.skus.map(s => [s.code, s.price])))
const ready = computed(() => !!payload.value.title && rows.some(row => row.selected) && !busy.value)
watch(payload, () => { result.value = undefined; failed.value = false })

async function submit(preview: boolean) {
  if (!ready.value) return
  busy.value = true
  failed.value = false
  try {
    const saved = await simulator.product(payload.value, preview)
    if (preview) result.value = saved
    else emit('saved', saved.id)
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <form class="space-y-4 rounded-xl border bg-card p-4 md:p-6" @submit.prevent="submit(false)">
    <h2 class="font-semibold">{{ t(product ? 'avanfinity.edit' : 'avanfinity.create') }}</h2>
    <fieldset :disabled="busy" class="grid min-w-0 gap-3 text-sm md:grid-cols-[2fr_1fr_1fr]">
      <label class="space-y-1">{{ t('avanfinity.name') }}<Input v-model="title" maxlength="90" required /></label>
      <label class="space-y-1">{{ t('avanfinity.percent') }}<Input v-model="percent" inputmode="decimal" required /></label>
      <label class="space-y-1">{{ t('avanfinity.cap') }}<Input v-model="cap" inputmode="decimal" required /></label>
    </fieldset>
    <p class="text-xs leading-5 text-muted-foreground">{{ t('avanfinity.explain') }}</p>
    <div class="overflow-x-auto rounded-lg border">
      <table class="w-full whitespace-nowrap text-left text-sm">
        <thead class="bg-muted/50 text-xs text-muted-foreground">
          <tr><th v-for="key in ['sku','enabled','override','cost','price','debit']" :key="key" class="p-3">{{ t('avanfinity.' + key) }}</th></tr>
        </thead>
        <tbody class="divide-y">
          <tr v-for="row in rows" :key="row.code" :class="row.selected ? 'bg-primary/[.035]' : ''">
            <td class="p-3">
              <label class="flex cursor-pointer items-center gap-2">
                <Checkbox :model-value="row.selected" :disabled="busy" @update:model-value="v => { row.selected = v === true; if (!row.selected) row.active = false }" />
                <span>{{ row.quote.plan }} · {{ row.quote.country }} <small class="text-muted-foreground">{{ row.quote.currency }}</small></span>
              </label>
            </td>
            <td class="p-3"><Checkbox :model-value="row.active" :aria-label="t('avanfinity.enabled') + ' ' + row.code" :disabled="busy || !row.selected" @update:model-value="v => row.active = v === true" /></td>
            <td class="p-2"><Input v-model="row.markup" class="w-24" inputmode="decimal" :disabled="busy || !row.selected" :aria-label="t('avanfinity.override') + ' ' + row.code" :placeholder="t('avanfinity.inherit')" /></td>
            <td class="p-3 tabular-nums">{{ prices.get(row.code)?.cost_cny ?? '—' }}</td>
            <td class="p-3 font-semibold tabular-nums">{{ prices.get(row.code)?.sale_cny ?? '—' }}</td>
            <td class="p-3 tabular-nums">{{ prices.get(row.code)?.debit_usd ?? '—' }}</td>
          </tr>
          <tr v-for="sku in removed" :key="sku.code">
            <td colspan="6" class="p-3 text-muted-foreground">{{ sku.code }} · {{ t('avanfinity.removed') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="failed" role="alert" class="text-sm text-destructive">{{ t('avanfinity.error') }}</p>
    <div class="flex flex-wrap justify-end gap-2">
      <Button type="button" variant="ghost" :disabled="busy" @click="emit('close')">{{ t('avanfinity.cancel') }}</Button>
      <Button type="button" variant="outline" :disabled="!ready" @click="submit(true)">{{ t('avanfinity.preview') }}</Button>
      <Button type="submit" :disabled="!ready">{{ t('avanfinity.save') }}</Button>
    </div>
  </form>
</template>
