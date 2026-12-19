<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChartNoAxesColumn, RefreshCw } from 'lucide-vue-next'
import { funnelStages, groupBuys, type Campaign, type CampaignMetrics } from '@/api/groupBuys'
import { Button } from '@/components/ui/button'
import { Dialog, DialogDescription, DialogHeader, DialogScrollContent, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { getLocalizedText } from '@/utils/format'

const props = defineProps<{ campaign: Campaign }>()
const { t } = useI18n()
const metrics = ref<CampaignMetrics>()
const loading = ref(false)
const maximum = computed(() => Math.max(1, ...funnelStages.map(key => metrics.value?.[key] ?? 0)))
const figures = ['lift_per_100', 'acquisition_cost', 'contribution', 'spent'] as const
const cohorts = [
  { key: 'eligible', attributed: 'attributed' },
  { key: 'control', attributed: 'control_attributed' },
] as const
async function load() {
  if (loading.value) return
  loading.value = true
  metrics.value = undefined
  try {
    metrics.value = await groupBuys.metrics(props.campaign.id)
  } catch {
    // Keep the dialog open for a retry.
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <Dialog @update:open="open => open && load()">
    <DialogTrigger as-child>
      <Button variant="outline" size="sm"><ChartNoAxesColumn />{{ t('groupBuys.metrics') }}</Button>
    </DialogTrigger>
    <DialogScrollContent class="max-w-4xl p-4 text-sm sm:p-6">
      <DialogHeader class="pr-6">
        <DialogTitle>{{ t('groupBuys.metrics') }} · #{{ campaign.id }} {{ getLocalizedText(campaign.names) || campaign.name }}</DialogTitle>
        <DialogDescription>{{ t('groupBuys.attributionHint') }}</DialogDescription>
      </DialogHeader>
      <p v-if="!metrics" class="p-6 text-center text-muted-foreground">{{ t(loading ? 'admin.common.loading' : 'groupBuys.failed') }}</p>
      <template v-else>
        <dl class="grid grid-cols-2 gap-2 tabular-nums sm:grid-cols-4">
          <div v-for="key in figures" :key="key" class="min-w-0 rounded-lg border bg-muted/30 p-3">
            <dt class="text-xs text-muted-foreground">{{ t('groupBuys.' + key) }}</dt>
            <dd class="mt-1 break-all text-lg font-semibold">
              {{ metrics[key] == null ? '—' : (key === 'lift_per_100' ? '' : '¥') + metrics[key] }}
            </dd>
          </div>
        </dl>
        <p v-if="metrics.lift_per_100 == null || Number(metrics.lift_per_100) <= 0"
          class="rounded-lg bg-amber-500/10 px-3 py-2 text-amber-800 dark:text-amber-300" role="status">
          {{ t(metrics.lift_per_100 == null ? 'groupBuys.insufficient' : 'groupBuys.noLift') }}
        </p>
        <div class="grid gap-5 sm:grid-cols-2">
          <div>
            <h3 class="mb-3 font-semibold">{{ t('groupBuys.funnel') }}</h3>
            <dl class="grid grid-cols-[auto_1fr_auto] items-center gap-x-3 gap-y-2 tabular-nums">
              <template v-for="key in funnelStages" :key="key">
                <dt class="text-muted-foreground">{{ t('groupBuys.stage_' + key) }}</dt>
                <dd class="col-span-2 grid grid-cols-[1fr_auto] items-center gap-3">
                  <span aria-hidden="true" class="h-2 overflow-hidden rounded-full bg-muted">
                    <span class="block h-full rounded-full" :class="key === 'refunded' ? 'bg-amber-500' : 'bg-primary/80'"
                      :style="{width: (metrics[key] / maximum * 100) + '%'}" />
                  </span>
                  <span class="min-w-10 text-right">{{ metrics[key] }}</span>
                </dd>
              </template>
            </dl>
          </div>
          <div class="space-y-3">
            <h3 class="font-semibold">{{ t('groupBuys.cohorts') }}</h3>
            <div v-for="cohort in cohorts" :key="cohort.key" class="rounded-lg border p-3">
              <strong>{{ t(cohort.key === 'eligible' ? 'groupBuys.experimental' : 'groupBuys.control') }}</strong>
              <p class="mt-1 tabular-nums">{{ t('groupBuys.cohortCount', { size: metrics[cohort.key], n: metrics[cohort.attributed] }) }}</p>
            </div>
            <p class="tabular-nums">{{ t('groupBuys.repeats', { week: metrics.repeat_7d, month: metrics.repeat_30d }) }}</p>
            <p class="text-xs leading-5 text-muted-foreground">{{ t('groupBuys.metricsHint') }}</p>
          </div>
        </div>
      </template>
      <Button class="justify-self-end" variant="outline" :disabled="loading" @click="load"><RefreshCw />{{ t('admin.common.refresh') }}</Button>
    </DialogScrollContent>
  </Dialog>
</template>
