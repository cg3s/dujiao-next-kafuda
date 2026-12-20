<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Info, Save } from 'lucide-vue-next'
import { languages, points, type Campaign, type CampaignInput } from '@/api/points'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { confirmAction } from '@/utils/confirm'
import { notifyError, notifySuccess } from '@/utils/notify'
import { campaignInput, validNumber } from './form'

const props = defineProps<{ current?: Campaign; editable: boolean; bonus: number }>()
const emit = defineEmits<{ saved: [row: Campaign] }>()
const draft = defineModel<CampaignInput>('draft', { required: true })
const busy = defineModel<boolean>('busy', { required: true })
const { t } = useI18n()
const payload = computed(() => campaignInput(draft.value, props.current))
const summary = computed(() => {
  const c = draft.value
  if (!validNumber(c.per_user_limit) || !validNumber(c.cost)) return t('points.numberHint')
  const cap = t('points.capSummary', { n: c.per_user_limit })
  if (!props.bonus) return cap
  return cap + ' ' + t('points.bonusSummary', { count: Math.min(c.per_user_limit, Math.floor(props.bonus / c.cost)) })
})

async function save() {
  if (busy.value || !props.editable) return
  const input = payload.value
  if (!input) return notifyError(t('points.invalid'))
  busy.value = true
  try {
    if ((props.current?.enabled || input.enabled) && !await confirmAction({
      title: t('points.apply'),
      description: [summary.value, t('points.scopeHint')].join('\n'),
    })) return
    emit('saved', await points.saveCampaign(props.current?.id ?? 0, input))
    notifySuccess(t('points.saved'))
  } catch {
    // Keep the existing version until the operator refreshes or a save succeeds.
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <form class="grid min-w-0 gap-4 rounded-2xl border bg-card p-5 shadow-sm" @submit.prevent="save">
    <header class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-semibold">{{ t(current ? 'points.campaign' : 'points.new') }}</h2>
      <label class="flex items-center gap-2">
        <Switch v-model="draft.enabled" :aria-label="t('points.publish')" :disabled="!editable || busy" />
        {{ t('points.publish') }}
      </label>
    </header>
    <fieldset :disabled="!editable || busy" class="grid min-w-0 gap-3">
      <legend class="mb-2">{{ t('points.name') }}</legend>
      <label v-for="lang in languages" :key="lang" class="grid min-w-0 gap-1.5 sm:grid-cols-[6rem_minmax(0,1fr)] sm:items-center">
        <span class="text-xs text-muted-foreground">{{ t('points.languages.' + lang) }}</span>
        <Input v-model="draft.name[lang]" :name="lang" type="text" :placeholder="t('points.nameHint')" />
      </label>
      <div class="grid min-w-0 gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1.5">
          {{ t('points.start') }}
          <Input v-model="draft.starts_at" class="w-full" type="date" name="starts_at" required />
        </label>
        <label class="grid min-w-0 gap-1.5">
          {{ t('points.end') }}
          <Input v-model="draft.ends_at" class="w-full" type="date" name="ends_at" :min="draft.starts_at" required />
        </label>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('points.timeHint') }}</p>
      <div class="grid min-w-0 gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 content-between gap-1.5">
          {{ t('points.cost') }}
          <Input v-model.number="draft.cost" type="number" min="1" max="999999" step="1" name="cost" required />
        </label>
        <label class="grid min-w-0 content-between gap-1.5">
          {{ t('points.cap') }}
          <Input v-model.number="draft.per_user_limit" type="number" min="1" max="999999" step="1" name="per_user_limit" required />
        </label>
      </div>
    </fieldset>
    <div class="flex items-start gap-2 rounded-xl bg-indigo-500/10 p-3 text-xs leading-5 text-indigo-800 dark:text-indigo-200" aria-live="polite">
      <Info class="mt-0.5 size-4 shrink-0" />{{ summary }}
    </div>
    <p class="text-xs leading-5 text-muted-foreground">{{ t('points.scopeHint') }}</p>
    <Button v-if="editable" type="submit" :disabled="busy">
      <Save />{{ t('points.saveCampaign') }}
    </Button>
  </form>
</template>
